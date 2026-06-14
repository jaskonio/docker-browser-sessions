#!/bin/bash

SCREEN_RESOLUTION=${SCREEN_RESOLUTION:-"1920x1080x24"}
DISPLAY_NUM=${DISPLAY_NUM:-99}
export DISPLAY=":$DISPLAY_NUM"
ENABLE_VNC=${ENABLE_VNC:-"true"}
VNC_PORT=${VNC_PORT:-5900}
PW_PORT=${PW_PORT:-3000}

clean() {
    [ -n "${PW_PID:-}" ]      && kill -TERM "$PW_PID"      2>/dev/null || true
    [ -n "${X11VNC_PID:-}" ]  && kill -TERM "$X11VNC_PID"  2>/dev/null || true
    [ -n "${XVFB_PID:-}" ]   && kill -TERM "$XVFB_PID"    2>/dev/null || true
}

trap clean SIGINT SIGTERM

/usr/bin/xvfb-run -l -n "$DISPLAY_NUM" \
    -s "-ac -screen 0 $SCREEN_RESOLUTION -noreset -listen tcp" \
    /usr/bin/fluxbox -display "$DISPLAY" -log /dev/null 2>/dev/null &
XVFB_PID=$!

# wmctrl -m queries the WM via EWMH — fails until fluxbox is ready.
# Placed in the 'until' condition so failures don't trigger an early exit.
until DISPLAY="$DISPLAY" wmctrl -m >/dev/null 2>&1; do
    sleep 0.1
done

if [ "${ENABLE_VNC}" == "true" ]; then
    x11vnc \
        -display "$DISPLAY" \
        -nopw \
        -shared \
        -forever \
        -loop500 \
        -rfbport "$VNC_PORT" \
        -rfbportv6 "$VNC_PORT" \
        -logfile /dev/null &
    X11VNC_PID=$!
fi

npx "playwright@${PW_VERSION}" run-server \
    --port "$PW_PORT" \
    --host 0.0.0.0 &
PW_PID=$!

wait
