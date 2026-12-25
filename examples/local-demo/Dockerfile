FROM golang:1.25.7-bookworm AS build

RUN apt-get update && apt-get install -y --no-install-recommends cmake g++ git ca-certificates \
    && rm -rf /var/lib/apt/lists/*

WORKDIR /workspace
COPY go.mod go.sum ./
RUN go mod download
COPY . .

RUN git clone --depth 1 --branch v1.2.1 https://github.com/tevador/RandomX.git /tmp/RandomX \
    && cmake -S /tmp/RandomX -B /tmp/RandomX/build -DBUILD_SHARED_LIBS=ON -DCMAKE_BUILD_TYPE=Release \
    && cmake --build /tmp/RandomX/build --target randomx --parallel 2 \
    && mkdir -p /out/bin /out/lib/bettor \
    && go build -tags localdemo -buildvcs=false -o /out/bin/bettor ./src \
    && install -m 0755 /tmp/RandomX/build/librandomx.so /out/lib/bettor/librandomx.so

FROM debian:bookworm-slim

RUN apt-get update && apt-get install -y --no-install-recommends ca-certificates libstdc++6 \
    && rm -rf /var/lib/apt/lists/*
COPY --from=build /out/bin/bettor /usr/local/bin/bettor
COPY --from=build /out/lib/bettor/librandomx.so /usr/local/lib/bettor/librandomx.so

ENTRYPOINT ["/usr/local/bin/bettor"]
