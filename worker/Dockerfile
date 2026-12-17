FROM alpine:latest
RUN apk add --no-cache mpd mpc
COPY mpd.conf /etc/mpd.conf
CMD ["mpd", "--no-daemon", "/etc/mpd.conf"]
