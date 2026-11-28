use std::time::Duration;

use serde::Serialize;
use serde_json::{json, Value};

#[derive(Serialize)]
struct NativeResponse {
    status: u16,
    body: Value,
}

fn allowed_base(base: &str) -> bool {
    let base = base.trim_end_matches('/');
    base.starts_with("https://")
        || base.starts_with("http://127.0.0.1:")
        || base.starts_with("http://localhost:")
}

fn allowed_path(path: &str) -> bool {
    path.starts_with("/api/v1/") && !path.contains("..") && !path.contains("//") && path.len() < 120
}

#[tauri::command]
async fn docket_api(base: String, path: String, body: Value) -> Result<NativeResponse, String> {
    if !allowed_base(&base) {
        return Err("The native bridge accepts HTTPS targets or a loopback API only.".into());
    }
    if !allowed_path(&path) {
        return Err("The native bridge only proxies /api/v1/ paths.".into());
    }

    let url = format!("{}{}", base.trim_end_matches('/'), path);
    let client = reqwest::Client::builder()
        .timeout(Duration::from_secs(75))
        .build()
        .map_err(|error| format!("cannot build the HTTP client: {error}"))?;

    let response = client
        .post(url)
        .header("content-type", "application/json")
        .header("origin", "tauri://localhost")
        .json(&body)
        .send()
        .await
        .map_err(|error| format!("cannot reach the Docket API: {error}"))?;

    let status = response.status().as_u16();
    let text = response
        .text()
        .await
        .map_err(|error| format!("cannot read the Docket API response: {error}"))?;
    let body = serde_json::from_str::<Value>(&text).unwrap_or_else(|_| {
        json!({
            "error": {
                "code": "invalid_response",
                "message": if text.is_empty() { "empty response".to_string() } else { text }
            }
        })
    });

    Ok(NativeResponse { status, body })
}

#[cfg_attr(mobile, tauri::mobile_entry_point)]
pub fn run() {
    tauri::Builder::default()
        .invoke_handler(tauri::generate_handler![docket_api])
        .run(tauri::generate_context!())
        .expect("error while running Docket");
}

#[cfg(test)]
mod tests {
    use super::{allowed_base, allowed_path, docket_api};

    use std::io::{Read, Write};
    use std::net::TcpListener;
    use std::thread;

    #[test]
    fn bridge_accepts_https_and_loopback() {
        assert!(allowed_base(
            "https://o4a2j9qqle.execute-api.ap-south-1.amazonaws.com/Prod"
        ));
        assert!(allowed_base("http://127.0.0.1:8765"));
        assert!(allowed_base("http://localhost:8765/"));
    }

    #[test]
    fn bridge_rejects_public_http_and_path_tricks() {
        assert!(!allowed_base("http://flagsmith.example.com"));
        assert!(!allowed_base("file:///etc/passwd"));
        assert!(!allowed_path(
            "/api/v1/release/check?target=http://169.254.169.254"
        ));
        assert!(!allowed_path("/api/v1/../admin"));
        assert!(allowed_path("/api/v1/release/check"));
        assert!(allowed_path("/api/v1/verify"));
    }

    #[tokio::test]
    async fn bridge_posts_and_returns_status_and_body() {
        let listener = TcpListener::bind("127.0.0.1:0").expect("bind loopback");
        let port = listener.local_addr().expect("local addr").port();
        let server = thread::spawn(move || {
            let (mut stream, _) = listener.accept().expect("accept");
            let mut request = [0u8; 4096];
            let _ = stream.read(&mut request);
            let body = r#"{"data":{"state":"winner","exit_code":0}}"#;
            let response = format!(
                "HTTP/1.1 200 OK\r\ncontent-type: application/json\r\ncontent-length: {}\r\nconnection: close\r\n\r\n{}",
                body.len(),
                body
            );
            stream
                .write_all(response.as_bytes())
                .expect("write response");
        });

        let result = docket_api(
            format!("http://127.0.0.1:{port}"),
            "/api/v1/release/check".to_string(),
            serde_json::json!({"environment":"env"}),
        )
        .await
        .expect("native bridge response");

        server.join().expect("server join");
        assert_eq!(result.status, 200);
        assert_eq!(result.body["data"]["state"], "winner");
    }
}
