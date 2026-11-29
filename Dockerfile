# The Docket CLI and the console API in one small image.
#
#   docker build -t docket .
#   docker run -p 8765:8765 docket                    # the API
#   docker run --rm docket gate --config /work/docket.toml   # the CLI
#
# The API refuses private and link-local Flagsmith addresses unless DOCKET_ALLOW_PRIVATE_TARGETS=1,
# so a Flagsmith on localhost needs that variable set (and only on a machine you trust).
FROM python:3.12-slim

ENV PYTHONDONTWRITEBYTECODE=1 \
    PYTHONUNBUFFERED=1 \
    PIP_NO_CACHE_DIR=1 \
    PIP_DISABLE_PIP_VERSION_CHECK=1

WORKDIR /app
COPY requirements.txt .
RUN pip install -r requirements.txt "uvicorn>=0.30,<1"

COPY docket ./docket
COPY server ./server
COPY docker/entrypoint.sh /usr/local/bin/docket-entrypoint

RUN useradd --system --uid 10001 --no-create-home docket \
 && chmod 755 /usr/local/bin/docket-entrypoint
USER docket
WORKDIR /work

ENV PYTHONPATH=/app
EXPOSE 8765
HEALTHCHECK --interval=30s --timeout=3s --start-period=5s \
  CMD python -c "import urllib.request,os;urllib.request.urlopen('http://127.0.0.1:%s/api/v1/health'%os.environ.get('PORT','8765'),timeout=2)" || exit 1

ENTRYPOINT ["docket-entrypoint"]
CMD ["serve"]
