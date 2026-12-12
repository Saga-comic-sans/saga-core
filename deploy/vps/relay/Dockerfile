FROM golang:1.16-buster AS build
ENV GO111MODULE=off GOPATH=/src/ngrok
RUN git clone https://github.com/inconshreveable/ngrok.git /src/ngrok \
 && git -C /src/ngrok checkout -q 61d48289f3bf5918aca57cf966e74906bb85e4cd
WORKDIR /src/ngrok
RUN git clone -q -b v0 https://github.com/inconshreveable/go-update.git src/gopkg.in/inconshreveable/go-update.v0 \
 && git clone -q https://github.com/rivo/uniseg.git src/github.com/rivo/uniseg
RUN printf '%s\n' '#!/bin/sh' \
      'for g in $(find src -name .git -type d); do' \
      '  r=$(dirname "$g")' \
      '  c=$(git -C "$r" rev-list -n1 --before=2021-06-01 HEAD)' \
      '  git -C "$r" checkout -q "$c" && echo "pinned $r $c"' \
      'done' > /usr/local/bin/pin && chmod +x /usr/local/bin/pin
COPY out/ca.crt assets/client/tls/ngrokroot.crt
RUN make assets BUILDTAGS=release >/dev/null \
 && for i in 1 2 3; do go get -d -tags release ngrok/... 2>/dev/null; pin >/dev/null; done; pin
RUN CGO_ENABLED=0 go install -tags release ngrok/main/ngrokd ngrok/main/ngrok

FROM alpine:3.22
RUN adduser -D -H -u 10001 ngrok
COPY --from=build /src/ngrok/bin/ngrok /src/ngrok/bin/ngrokd /usr/local/bin/
USER ngrok
ENTRYPOINT ["/usr/local/bin/ngrok"]
