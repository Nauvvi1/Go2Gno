# syntax=docker/dockerfile:1
# Official Gno v1.8.1 image index digest from the gnolang/gno release.
FROM ghcr.io/gnolang/gno/gno:v1.8.1@sha256:ba8907135e64faa9a03a5e2feb077af5524291d8092edabe4d6509d05af0432e AS gno
FROM vcr.vercel.com/vercel/sandbox/ubuntu:latest
USER root
COPY --from=gno /usr/bin/gno /usr/bin/gno
COPY --from=gno /gnoroot/ /gnoroot/
ENV GNOROOT=/gnoroot
RUN chmod 755 /usr/bin/gno && /usr/bin/gno version && test -d /gnoroot/gnovm/stdlibs && test -d /gnoroot/gnovm/tests/stdlibs
# Never run validation as root. The SDK starts commands as ubuntu by default.
USER ubuntu
