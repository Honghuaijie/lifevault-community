FROM golang:1.22 AS builder

RUN apt-get update && apt-get install -y --no-install-recommends \
        pkg-config \
        libvips-dev \
        libheif-dev \
        ffmpeg \
    && rm -rf /var/lib/apt/lists/*

COPY . /src
WORKDIR /src

RUN GOPROXY=https://goproxy.cn make build

FROM debian:stable-slim

RUN apt-get update && apt-get install -y --no-install-recommends \
        ca-certificates \
        netbase \
        tzdata \
        ffmpeg \
        libvips42 \
        libheif1 \
    && rm -rf /var/lib/apt/lists/ \
    && apt-get autoremove -y \
    && apt-get autoclean -y

COPY --from=builder /src/bin /app
COPY ./configs /data/conf
VOLUME /logs

WORKDIR /app

EXPOSE 10005
EXPOSE 11005

CMD ["./lifevault-service", "-conf", "/data/conf", "-env", "prod"]
