#!/bin/bash
set -e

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

# xvfb-run manages the Xvfb lifecycle; fluxbox runs as its client so the
# display stays alive as long as the container is up.
/usr/bin/xvfb-run -l -n "$DISPLAY_NUM" \
    -s "-ac -screen 0 $SCREEN_RESOLUTION -noreset -listen tcp" \
    /usr/bin/fluxbox -display "$DISPLAY" -log /dev/null 2>/dev/null &
XVFB_PID=$!

# Wait until the window manager is actually responding — not just Xvfb.
# wmctrl -m queries the WM via EWMH; it fails until fluxbox is ready.
# Using xdpyinfo here is NOT enough: it passes as soon as Xvfb is up,
# before fluxbox starts, leaving a black screen in VNC.
retcode=1
until [ $retcode -eq 0 ]; do
    DISPLAY="$DISPLAY" wmctrl -m >/dev/null 2>&1
    retcode=$?
    [ $retcode -ne 0 ] && sleep 0.1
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

# Browsers launched by playwright inherit DISPLAY=:$DISPLAY_NUM automatically.
npx "playwright@1.60.0" run-server \
    --port "$PW_PORT" \
    --host 0.0.0.0 &
PW_PID=$!

wait
