//! Blocking client for the Docket console API (`server/app.py`).
//!
//! Endpoints: `GET /api/v1/health`, `GET /api/v1/demo`, `POST /api/v1/release/check`,
//! `POST /api/v1/release/ship`, `POST /api/v1/verify`. Success bodies are
//! `{data, meta}`; failures are `{error: {code, message, details?, docket?}}`.
//! Secrets are only ever placed in a request body, never in a URL or a log.

use crate::model::{DemoSnapshot, ReleaseResult};
use serde_json::{Value, json};
use std::time::Duration;

/// What the user wants checked or shipped.
#[derive(Clone)]
pub struct Target {
    /// Flagsmith base URL (the contract calls this `base`).
    pub base: String,
    pub environment: String,
    pub token: String,
    /// Release TOML text.
    pub config: String,
    pub events_url: Option<String>,
}

#[derive(Debug, Clone, PartialEq)]
pub enum ApiFailure {
    /// No HTTP response at all.
    Network(String),
    /// The server answered with an error envelope.
    Http {
        status: u16,
        code: String,
        message: String,
        details: Vec<(String, String)>,
        /// Present on `release_blocked`: the full docket that blocked the ship.
        docket: Option<Box<ReleaseResult>>,
    },
    /// 2xx but not the shape the contract promises.
    Decode(String),
}

impl ApiFailure {
    pub fn headline(&self) -> String {
        match self {
            ApiFailure::Network(m) => format!("Could not reach the API: {m}"),
            ApiFailure::Http {
                status,
                code,
                message,
                ..
            } => format!("{message} ({code}, HTTP {status})"),
            ApiFailure::Decode(m) => format!("Unexpected response: {m}"),
        }
    }
}

#[derive(Debug, Clone)]
pub struct Shipped {
    pub record: Value,
    pub markdown: String,
}

pub struct Api {
    base: String,
    agent: ureq::Agent,
}

fn agent() -> ureq::Agent {
    ureq::Agent::config_builder()
        .http_status_as_error(false)
        // Never follow a redirect: it would re-send a body that carries the token to another
        // host. The Python server refuses them for the same reason.
        .max_redirects(0)
        .timeout_global(Some(Duration::from_secs(60)))
        .build()
        .into()
}

pub fn target_body(target: &Target) -> serde_json::Map<String, Value> {
    let mut body = serde_json::Map::new();
    body.insert("base".into(), json!(target.base.trim()));
    body.insert("environment".into(), json!(target.environment.trim()));
    body.insert("token".into(), json!(target.token));
    body.insert("config".into(), json!(target.config));
    if let Some(url) = target
        .events_url
        .as_deref()
        .map(str::trim)
        .filter(|u| !u.is_empty())
    {
        body.insert("events_url".into(), json!(url));
    }
    body
}

pub fn ship_body(target: &Target, signing_key: &str, actor: &str) -> Value {
    let mut body = target_body(target);
    body.insert("confirm".into(), json!(true));
    if !signing_key.is_empty() {
        body.insert("signing_key".into(), json!(signing_key));
    }
    body.insert("actor".into(), json!(actor));
    Value::Object(body)
}

fn parse_failure(status: u16, text: &str) -> ApiFailure {
    if (300..400).contains(&status) {
        return ApiFailure::Http {
            status,
            code: "redirect_refused".into(),
            message: "the server redirected the request and Docket does not follow redirects; \
                      check the API URL (http versus https, a trailing path)"
                .into(),
            details: vec![],
            docket: None,
        };
    }
    let value: Value = match serde_json::from_str(text) {
        Ok(v) => v,
        Err(_) => {
            return ApiFailure::Http {
                status,
                code: "http_error".into(),
                message: format!("server returned HTTP {status} without a JSON error"),
                details: vec![],
                docket: None,
            };
        }
    };
    let err = value.get("error").cloned().unwrap_or(Value::Null);
    let text_of = |key: &str| err.get(key).and_then(Value::as_str).map(str::to_string);
    let details = err
        .get("details")
        .and_then(Value::as_array)
        .map(|rows| {
            rows.iter()
                .map(|row| {
                    (
                        row.get("field")
                            .and_then(Value::as_str)
                            .unwrap_or("")
                            .to_string(),
                        row.get("message")
                            .and_then(Value::as_str)
                            .unwrap_or("")
                            .to_string(),
                    )
                })
                .collect()
        })
        .unwrap_or_default();
    let docket = err
        .get("docket")
        .and_then(|d| serde_json::from_value::<ReleaseResult>(d.clone()).ok())
        .map(Box::new);
    ApiFailure::Http {
        status,
        code: text_of("code").unwrap_or_else(|| "http_error".into()),
        message: text_of("message").unwrap_or_else(|| format!("HTTP {status}")),
        details,
        docket,
    }
}

impl Api {
    pub fn new(base: &str) -> Api {
        Api {
            base: base.trim().trim_end_matches('/').to_string(),
            agent: agent(),
        }
    }

    fn url(&self, path: &str) -> String {
        format!("{}{}", self.base, path)
    }

    fn finish(
        &self,
        response: Result<ureq::http::Response<ureq::Body>, ureq::Error>,
    ) -> Result<Value, ApiFailure> {
        let mut response = response.map_err(|e| ApiFailure::Network(e.to_string()))?;
        let status = response.status().as_u16();
        let text = response
            .body_mut()
            .read_to_string()
            .map_err(|e| ApiFailure::Network(e.to_string()))?;
        if !(200..300).contains(&status) {
            return Err(parse_failure(status, &text));
        }
        serde_json::from_str(&text).map_err(|e| ApiFailure::Decode(e.to_string()))
    }

    fn get(&self, path: &str) -> Result<Value, ApiFailure> {
        self.finish(self.agent.get(&self.url(path)).call())
    }

    fn post(&self, path: &str, body: &Value) -> Result<Value, ApiFailure> {
        let bytes = serde_json::to_vec(body).map_err(|e| ApiFailure::Decode(e.to_string()))?;
        self.finish(
            self.agent
                .post(&self.url(path))
                .header("content-type", "application/json")
                .send(&bytes[..]),
        )
    }

    pub fn health(&self) -> Result<(), ApiFailure> {
        let value = self.get("/api/v1/health")?;
        match value.get("status").and_then(Value::as_str) {
            Some("ok") => Ok(()),
            other => Err(ApiFailure::Decode(format!("health status was {other:?}"))),
        }
    }

    pub fn demo(&self) -> Result<DemoSnapshot, ApiFailure> {
        let value = self.get("/api/v1/demo")?;
        serde_json::from_value(value).map_err(|e| ApiFailure::Decode(e.to_string()))
    }

    pub fn check(&self, target: &Target) -> Result<ReleaseResult, ApiFailure> {
        let value = self.post("/api/v1/release/check", &Value::Object(target_body(target)))?;
        let data = value
            .get("data")
            .cloned()
            .ok_or_else(|| ApiFailure::Decode("missing data".into()))?;
        serde_json::from_value(data).map_err(|e| ApiFailure::Decode(e.to_string()))
    }

    pub fn ship(
        &self,
        target: &Target,
        signing_key: &str,
        actor: &str,
    ) -> Result<Shipped, ApiFailure> {
        let value = self.post(
            "/api/v1/release/ship",
            &ship_body(target, signing_key, actor),
        )?;
        let record = value
            .get("data")
            .cloned()
            .ok_or_else(|| ApiFailure::Decode("missing data".into()))?;
        let markdown = value
            .pointer("/meta/markdown")
            .and_then(Value::as_str)
            .unwrap_or("")
            .to_string();
        Ok(Shipped { record, markdown })
    }

    pub fn verify(&self, record: &Value, signing_key: &str) -> Result<(bool, String), ApiFailure> {
        let value = self.post(
            "/api/v1/verify",
            &json!({"record": record, "signing_key": signing_key}),
        )?;
        let data = value
            .get("data")
            .ok_or_else(|| ApiFailure::Decode("missing data".into()))?;
        Ok((
            data.get("valid").and_then(Value::as_bool).unwrap_or(false),
            data.get("message")
                .and_then(Value::as_str)
                .unwrap_or("")
                .to_string(),
        ))
    }
}

#[cfg(test)]
mod tests {
    use super::*;
    use std::io::{Read, Write};
    use std::net::TcpListener;
    use std::sync::mpsc;

    /// One-shot HTTP server: answers every request from `routes` and reports
    /// each raw request back so tests can assert on what was sent.
    fn serve(routes: Vec<(&'static str, u16, String)>) -> (String, mpsc::Receiver<String>) {
        let listener = TcpListener::bind("127.0.0.1:0").unwrap();
        let addr = listener.local_addr().unwrap();
        let (tx, rx) = mpsc::channel();
        std::thread::spawn(move || {
            for stream in listener.incoming() {
                let Ok(mut stream) = stream else { return };
                let mut buf = vec![0u8; 65536];
                let mut got = 0;
                loop {
                    let n = stream.read(&mut buf[got..]).unwrap_or(0);
                    got += n;
                    let text = String::from_utf8_lossy(&buf[..got]).to_string();
                    if let Some(idx) = text.find("\r\n\r\n") {
                        let len = text
                            .lines()
                            .find_map(|l| {
                                l.to_ascii_lowercase()
                                    .strip_prefix("content-length:")
                                    .map(|v| v.trim().parse::<usize>().unwrap_or(0))
                            })
                            .unwrap_or(0);
                        if got >= idx + 4 + len || n == 0 {
                            break;
                        }
                    } else if n == 0 {
                        break;
                    }
                }
                let request = String::from_utf8_lossy(&buf[..got]).to_string();
                let first = request.lines().next().unwrap_or("").to_string();
                let (status, body) = routes
                    .iter()
                    .find(|(route, _, _)| first.contains(route))
                    .map(|(_, s, b)| (*s, b.clone()))
                    .unwrap_or((
                        404,
                        r#"{"error":{"code":"nope","message":"no route"}}"#.into(),
                    ));
                let reply = format!(
                    "HTTP/1.1 {status} X\r\ncontent-type: application/json\r\ncontent-length: {}\r\nconnection: close\r\n\r\n{body}",
                    body.len()
                );
                let _ = stream.write_all(reply.as_bytes());
                let _ = tx.send(request);
            }
        });
        (format!("http://{addr}"), rx)
    }

    fn target() -> Target {
        Target {
            base: "https://flags.example".into(),
            environment: "env_1".into(),
            token: "tok-secret".into(),
            config: "[[experiment]]\nid = 1\n".into(),
            events_url: None,
        }
    }

    #[test]
    fn health_demo_and_check_round_trip() {
        let demo = include_str!("../assets/demo.json").to_string();
        let check = format!(
            r#"{{"data":{},"meta":{{"release":"x","source":"live","private_target":false}}}}"#,
            serde_json::to_string(&serde_json::from_str::<Value>(&demo).unwrap()["release"])
                .unwrap()
        );
        let (base, rx) = serve(vec![
            ("/api/v1/health", 200, r#"{"status":"ok"}"#.into()),
            ("/api/v1/demo", 200, demo),
            ("/api/v1/release/check", 200, check),
        ]);
        let api = Api::new(&format!("{base}/"));
        api.health().unwrap();
        assert_eq!(api.demo().unwrap().release.cases.len(), 2);
        let result = api.check(&target()).unwrap();
        assert_eq!(result.state, "blocked");
        let requests: Vec<String> = rx.try_iter().collect();
        let check_req = requests
            .iter()
            .find(|r| r.contains("release/check"))
            .unwrap();
        assert!(check_req.starts_with("POST /api/v1/release/check"));
        assert!(
            check_req
                .to_lowercase()
                .contains("content-type: application/json")
        );
        assert!(check_req.contains(r#""token":"tok-secret""#));
        assert!(
            !check_req.contains("events_url"),
            "empty events_url must be omitted"
        );
        assert!(
            !check_req.lines().next().unwrap().contains("tok-secret"),
            "token must never be in the URL"
        );
    }

    #[test]
    fn blocked_ship_carries_the_docket() {
        let demo: Value = serde_json::from_str(include_str!("../assets/demo.json")).unwrap();
        let body = json!({"error": {"code": "release_blocked", "message": "the docket is not cleared", "docket": demo["release"]}});
        let (base, _rx) = serve(vec![("/api/v1/release/ship", 409, body.to_string())]);
        let err = Api::new(&base).ship(&target(), "key", "me").unwrap_err();
        match err {
            ApiFailure::Http {
                status,
                code,
                docket,
                ..
            } => {
                assert_eq!((status, code.as_str()), (409, "release_blocked"));
                assert_eq!(docket.unwrap().cases.len(), 2);
            }
            other => panic!("{other:?}"),
        }
    }

    #[test]
    fn validation_errors_expose_field_details() {
        let body = r#"{"error":{"code":"validation_error","message":"request validation failed","details":[{"field":"body.environment","message":"String should match pattern"}]}}"#;
        let (base, _rx) = serve(vec![("/api/v1/release/check", 422, body.into())]);
        match Api::new(&base).check(&target()).unwrap_err() {
            ApiFailure::Http {
                details, status, ..
            } => {
                assert_eq!(status, 422);
                assert_eq!(
                    details,
                    vec![(
                        "body.environment".to_string(),
                        "String should match pattern".to_string()
                    )]
                );
            }
            other => panic!("{other:?}"),
        }
    }

    #[test]
    fn verify_and_ship_bodies_follow_the_contract() {
        let (base, rx) = serve(vec![
            (
                "/api/v1/verify",
                200,
                r#"{"data":{"valid":true,"message":"valid hmac-sha256 signature, key abc"}}"#
                    .into(),
            ),
            (
                "/api/v1/release/ship",
                200,
                r##"{"data":{"tool":"docket"},"meta":{"release":"r","markdown":"# done\n"}}"##
                    .into(),
            ),
        ]);
        let api = Api::new(&base);
        assert_eq!(
            api.verify(&json!({"a": 1}), "k").unwrap(),
            (true, "valid hmac-sha256 signature, key abc".into())
        );
        let shipped = api.ship(&target(), "", "lakshaya").unwrap();
        assert_eq!(shipped.markdown, "# done\n");
        let requests: Vec<String> = rx.try_iter().collect();
        let ship_req = requests
            .iter()
            .find(|r| r.contains("release/ship"))
            .unwrap();
        assert!(ship_req.contains(r#""confirm":true"#));
        assert!(ship_req.contains(r#""actor":"lakshaya""#));
        assert!(
            !ship_req.contains("signing_key"),
            "empty signing key must be omitted"
        );
        let verify_req = requests.iter().find(|r| r.contains("/verify")).unwrap();
        assert!(verify_req.contains(r#""signing_key":"k""#));
    }

    #[test]
    fn redirects_are_never_followed_so_the_token_stays_put() {
        // A 307 would make a client re-send the POST body, token included, to another host.
        let elsewhere = TcpListener::bind("127.0.0.1:0").unwrap();
        elsewhere.set_nonblocking(true).unwrap();
        let target_url = format!(
            "http://{}/api/v1/release/check",
            elsewhere.local_addr().unwrap()
        );
        let redirector = TcpListener::bind("127.0.0.1:0").unwrap();
        let base = format!("http://{}", redirector.local_addr().unwrap());
        std::thread::spawn(move || {
            if let Ok((mut stream, _)) = redirector.accept() {
                let mut buf = [0u8; 8192];
                let _ = stream.read(&mut buf);
                let reply = format!(
                    "HTTP/1.1 307 Temporary Redirect\r\nLocation: {target_url}\r\ncontent-length: 0\r\nconnection: close\r\n\r\n"
                );
                let _ = stream.write_all(reply.as_bytes());
                // Answer, then read whatever the client is still sending before closing. Closing a
                // socket that holds unread data makes Windows reset the connection, and the client
                // then reports an I/O error instead of the 307 this test is about.
                let _ = stream.flush();
                let _ = stream.shutdown(std::net::Shutdown::Write);
                let _ = stream.set_read_timeout(Some(std::time::Duration::from_millis(500)));
                while matches!(stream.read(&mut buf), Ok(n) if n > 0) {}
            }
        });
        let result = Api::new(&base).check(&target());
        std::thread::sleep(std::time::Duration::from_millis(300));
        assert!(
            elsewhere.accept().is_err(),
            "the redirect target was contacted with the request body"
        );
        match result.unwrap_err() {
            ApiFailure::Http {
                status: 307,
                code,
                message,
                ..
            } => {
                assert_eq!(code, "redirect_refused");
                assert!(
                    message.contains("API URL"),
                    "the message should say what to fix: {message}"
                );
            }
            other => panic!("{other:?}"),
        }
    }

    #[test]
    fn unreachable_server_is_a_network_failure() {
        let listener = TcpListener::bind("127.0.0.1:0").unwrap();
        let port = listener.local_addr().unwrap().port();
        drop(listener);
        match Api::new(&format!("http://127.0.0.1:{port}"))
            .health()
            .unwrap_err()
        {
            ApiFailure::Network(_) => {}
            other => panic!("{other:?}"),
        }
    }

    #[test]
    fn non_json_error_body_still_fails_cleanly() {
        let (base, _rx) = serve(vec![(
            "/api/v1/health",
            502,
            "<html>bad gateway</html>".into(),
        )]);
        match Api::new(&base).health().unwrap_err() {
            ApiFailure::Http {
                status: 502, code, ..
            } => assert_eq!(code, "http_error"),
            other => panic!("{other:?}"),
        }
    }
}
