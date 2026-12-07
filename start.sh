#!/bin/sh
# 生活看板启动脚本：停掉亚马逊界面 → 运行看板 → 退出时把界面还回去。
# 设备路径：/mnt/us/lifedash/start.sh
BASE=/mnt/us/lifedash
LOG="$BASE/lifedash.log"

# 在 /var/tmp 里跑：插 USB 时 /mnt/us 会被重新挂载成 U 盘，
# 脚本或程序留在那里会中途读不到，导致界面恢复不了。
if [ "$(dirname "$0")" != "/var/tmp" ]; then
    cp -pf "$0" /var/tmp/lifedash.sh
    chmod 777 /var/tmp/lifedash.sh
    exec /var/tmp/lifedash.sh "$@"
fi

if [ "$(id -u)" != 0 ]; then
    echo "需要 root 权限" >>"$LOG"
    exit 1
fi
if [ ! -f "$BASE/lifedash" ]; then
    echo "找不到 $BASE/lifedash" >>"$LOG"
    exit 1
fi

INIT_TYPE="sysv"
[ -f /etc/upstart/functions ] && INIT_TYPE="upstart"

# 同一时间只允许一个看板：书库里连点两次入口时，第二个直接退出。
# 否则两个看板会抢屏幕，手机编辑的端口也会被占。
LOCK=/tmp/lifedash.lock
if ! mkdir "$LOCK" 2>/dev/null; then
    OLD_PID=$(cat "$LOCK/pid" 2>/dev/null)
    case "$OLD_PID" in
        ''|*[!0-9]*) ;;
        *)
            if [ -r "/proc/$OLD_PID/cmdline" ] && tr '\000' ' ' <"/proc/$OLD_PID/cmdline" | grep -q lifedash; then
                echo "=== $(date) lifedash already running (pid $OLD_PID), new start ignored ===" >>"$LOG"
                exit 0
            fi
            ;;
    esac
    # 上一次没正常退出留下的空锁
    rm -f "$LOCK/pid"
    rmdir "$LOCK" 2>/dev/null
    mkdir "$LOCK" || exit 3
fi
echo $$ >"$LOCK/pid"

# 程序和 fbink 拷到 /var/tmp：vfat 上不一定有执行权限，插线时也可能消失。
cp -pf "$BASE/lifedash" /var/tmp/lifedash
chmod 777 /var/tmp/lifedash
FBINK_SRC=""
VOLUMD_STOPPED="no"
# 看板运行期间先冻结 volumd：否则一插上电脑，系统就会切进 U 盘模式，
# 拔线后亚马逊界面被重新拉起，和看板抢同一块屏幕。冻结后插电脑只充电，
# 退出看板时再解冻，如果此时还插着线，会正常进入 U 盘模式。
if pidof volumd >/dev/null 2>&1; then
    killall -STOP volumd 2>/dev/null && VOLUMD_STOPPED="yes"
fi
for c in /mnt/us/libkh/bin/fbink /mnt/us/koreader/fbink /usr/bin/fbink; do
    if [ -f "$c" ]; then
        FBINK_SRC="$c"
        break
    fi
done
if [ -n "$FBINK_SRC" ]; then
    cp -pf "$FBINK_SRC" /var/tmp/fbink
    chmod 777 /var/tmp/fbink
    LIFEDASH_FBINK=/var/tmp/fbink
    export LIFEDASH_FBINK
fi

echo "=== $(date) lifedash start (init=$INIT_TYPE fbink=${FBINK_SRC:-none}) ===" >>"$LOG"
lipc-set-prop com.lab126.powerd preventScreenSaver 1 >/dev/null 2>&1

restore() {
    lipc-set-prop com.lab126.powerd preventScreenSaver 0 >/dev/null 2>&1
    if [ "$INIT_TYPE" = "sysv" ]; then
        cd / && /etc/init.d/framework start >/dev/null 2>&1
    else
        cd / && start lab126_gui >/dev/null 2>&1
    fi
    [ "$VOLUMD_STOPPED" = "yes" ] && killall -CONT volumd 2>/dev/null
    rm -f "$LOCK/pid"
    rmdir "$LOCK" 2>/dev/null
    echo "=== $(date) lifedash stop, framework restarted ===" >>"$LOG"
}
trap 'restore; exit 0' INT TERM HUP

if [ "$INIT_TYPE" = "sysv" ]; then
    /etc/init.d/framework stop >/dev/null 2>&1
else
    # framework 停止时会给同组进程发 SIGTERM，先屏蔽掉。
    trap "" TERM
    stop lab126_gui >/dev/null 2>&1
    sleep 2
    trap - TERM
fi

/var/tmp/lifedash -dir "$BASE" "$@" >>"$LOG" 2>&1
RC=$?
restore
exit $RC
