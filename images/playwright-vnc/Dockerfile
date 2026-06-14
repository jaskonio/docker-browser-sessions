ARG PW_VERSION=1.60.0
ARG PW_DISTRO=noble

FROM mcr.microsoft.com/playwright:v${PW_VERSION}-${PW_DISTRO}

ARG PW_VERSION
ARG PW_DISTRO
ENV PW_VERSION=${PW_VERSION}
ENV PW_DISTRO=${PW_DISTRO}

RUN apt-get update && apt-get install -y --no-install-recommends \
        xvfb \
        x11vnc \
        fluxbox \
        wmctrl \
    && rm -rf /var/lib/apt/lists/*

ENV DISPLAY_NUM=99
ENV DISPLAY=:99
ENV SCREEN_RESOLUTION=1920x1080x24
ENV ENABLE_VNC=true
ENV VNC_PORT=5900
ENV PW_PORT=3000

COPY entrypoint.sh /entrypoint.sh
RUN chmod +x /entrypoint.sh

EXPOSE 3000 5900

ENTRYPOINT ["/entrypoint.sh"]
