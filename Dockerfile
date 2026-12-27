FROM scratch
COPY starmic /starmic
COPY StarMic-TV.apk StarMic-TV.json /
ENV STARMIC_ADDR=0.0.0.0:9321 STARMIC_DB=/data/starmic.sqlite STARMIC_APK=/StarMic-TV.apk STARMIC_DEMO=0
EXPOSE 9321
USER 65532:65532
ENTRYPOINT ["/starmic"]
