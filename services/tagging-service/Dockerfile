# syntax=docker/dockerfile:1
FROM python:3.11-slim-bookworm
WORKDIR /app
# Skip apt: slim + wheels; add libs only if a runtime ImportError names a .so.
COPY services/tagging-service/requirements.txt .
ENV PIP_EXTRA_INDEX_URL=https://download.pytorch.org/whl/cpu
RUN pip install --no-cache-dir -r requirements.txt
COPY services/tagging-service/ .
ENV PYTHONPATH=/app
ENV GRPC_LISTEN=0.0.0.0:50053
EXPOSE 50053
CMD ["python", "server.py"]
