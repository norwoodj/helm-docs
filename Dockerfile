FROM alpine:3.25

ARG TARGETPLATFORM
COPY ${TARGETPLATFORM}/helm-docs /usr/bin/

WORKDIR /helm-docs

ENTRYPOINT ["helm-docs"]
