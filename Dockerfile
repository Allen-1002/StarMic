# Reuse the trusted CA bundle already present in the required local library image.
FROM starmic-library:2.11.2 AS trust
FROM scratch
COPY --from=trust /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/ca-certificates.crt
COPY starmic /starmic
COPY StarMic-TV.apk StarMic-TV.json /
ENV STARMIC_ADDR=0.0.0.0:9321 STARMIC_DB=/data/starmic.sqlite STARMIC_APK=/StarMic-TV.apk STARMIC_DEMO=0
EXPOSE 9321
USER 65532:65532
ENTRYPOINT ["/starmic"]
