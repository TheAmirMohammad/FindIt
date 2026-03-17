FROM python:3.12-slim
COPY --from=ghcr.io/astral-sh/uv:latest /uv /usr/local/bin/uv
WORKDIR /app
COPY pyproject.toml uv.lock* ./
COPY findit_embed ./findit_embed
RUN uv sync --no-dev
ENTRYPOINT ["uv", "run", "--no-dev", "findit-embed"]
