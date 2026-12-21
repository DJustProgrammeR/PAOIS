#!/bin/bash
# =============================================================================
# Проверка состояния подержанного MacBook Pro (M4 Pro)
# Только чтение. Скрипт ничего не меняет на Mac.
#
# Запуск
#     sudo bash mac_check.sh            # Полная проверка (рекомендуется)
#     sudo bash mac_check.sh --stress   # Дополнительно запустить нагрузочный тест процессора на 2 минуты
#
# Для проверки сервера MDM запускайте скрипт при подключении к интернету.
# =============================================================================

STRESS=0
[ "$1" = "--stress" ] && STRESS=1

# =============================================================================
# Характеристики со слов продавца (по снимкам экрана из объявления).
# Обновите их при изменении объявления. Чтобы пропустить проверку, оставьте значение пустым ("").
# =============================================================================
EXPECT_CHIP="M4 Pro"
EXPECT_CPU_CORES="14"
EXPECT_GPU_CORES="20"
EXPECT_MEMORY_GB="24"
EXPECT_SSD_GB="512"                     # Apple указывает 512 ГБ, а macOS показывает около 500,28 ГБ
EXPECT_SSD_MODEL="APPLE SSD AP0512Z"
EXPECT_SSD_SERIAL="0ba02c43c0241c2c"
EXPECT_DISPLAY="3024 x 1964"            # Экран 14-дюймового MacBook Pro
EXPECT_BATTERY_SERIAL="F5DHJH000XG0000FWH"
EXPECT_BATTERY_CYCLES="36"
EXPECT_BATTERY_CYCLES_SLACK="15"        # Допустимое число дополнительных циклов с момента создания снимка экрана
EXPECT_BATTERY_MAXCAP="100"
EXPECT_BATTERY_CONDITION="Normal"
EXPECT_SMART="Verified"

# ---------- Вспомогательные функции вывода ----------
if [ -t 1 ]; then
  R=$'\033[31m'; G=$'\033[32m'; Y=$'\033[33m'; B=$'\033[1m'; N=$'\033[0m'
else
  R=""; G=""; Y=""; B=""; N=""
fi
FAILS=0; WARNS=0
SUMMARY=""

pass() { echo "  ${G}[PASS]${N} $1"; SUMMARY="${SUMMARY}${G}PASS${N}  $1"$'\n'; }
warn() { echo "  ${Y}[WARN]${N} $1"; WARNS=$((WARNS+1)); SUMMARY="${SUMMARY}${Y}WARN${N}  $1"$'\n'; }
fail() { echo "  ${R}[FAIL]${N} $1"; FAILS=$((FAILS+1)); SUMMARY="${SUMMARY}${R}FAIL${N}  $1"$'\n'; }
info() { echo "         $1"; }
section() { echo; echo "${B}=== $1 ===${N}"; }

# Получить значение по ключу из вывода system_profiler
get() { echo "$2" | grep -m1 "^ *$1:" | sed 's/^[^:]*: *//'; }

if [ "$(uname)" != "Darwin" ]; then
  echo "This script must be run on macOS."; exit 1
fi

IS_ROOT=0
[ "$(id -u)" -eq 0 ] && IS_ROOT=1

echo "${B}Used Mac condition check${N} - $(date)"
[ $IS_ROOT -eq 0 ] && echo "${Y}Not running as root: some checks will be skipped. Re-run with: sudo bash $0${N}"

HW=$(system_profiler SPHardwareDataType 2>/dev/null)

# =============================================================================
section "1. Hardware identity / specs"
# =============================================================================
MODEL_NAME=$(get "Model Name" "$HW")
MODEL_ID=$(get "Model Identifier" "$HW")
MODEL_NUM=$(get "Model Number" "$HW")
CHIP=$(get "Chip" "$HW")
CORES=$(get "Total Number of Cores" "$HW")
MEM=$(get "Memory" "$HW")
SERIAL=$(get "Serial Number (system)" "$HW")
FW=$(get "System Firmware Version" "$HW")
OSVER="$(sw_vers -productName) $(sw_vers -productVersion) ($(sw_vers -buildVersion))"
GPU_CORES=$(system_profiler SPDisplaysDataType 2>/dev/null | grep -m1 "Total Number of Cores" | sed 's/^[^:]*: *//')

info "Model:        $MODEL_NAME ($MODEL_ID)"
info "Model number: ${MODEL_NUM:-n/a}"
info "Chip:         $CHIP"
info "CPU cores:    $CORES"
info "GPU cores:    ${GPU_CORES:-n/a}"
info "Memory:       $MEM"
info "Serial:       $SERIAL   <- compare with the serial printed on the bottom case"
info "Firmware:     $FW"
info "macOS:        $OSVER"

echo "$MODEL_NAME" | grep -qi "MacBook Pro" && pass "Model is a MacBook Pro" || fail "Model is '$MODEL_NAME', not a MacBook Pro"
CPU_N=$(echo "$CORES" | awk '{print $1}')
GPU_N=$(echo "$GPU_CORES" | awk '{print $1}')
MEM_N=$(echo "$MEM" | awk '{print $1}')
# Варианты M4 Pro по числу ядер ЦП и ГП — 12 и 16 или 14 и 20 соответственно
if { [ "$CPU_N" = "14" ] && [ "$GPU_N" != "20" ]; } || { [ "$CPU_N" = "12" ] && [ "$GPU_N" != "16" ]; }; then
  warn "CPU/GPU core combination ($CPU_N/$GPU_N) doesn't match a standard M4 Pro config (12/16 or 14/20)"
fi

# Первая буква номера модели указывает способ продажи, суффикс — рынок или регион
if [ -n "$MODEL_NUM" ]; then
  FIRST=$(echo "$MODEL_NUM" | cut -c1)
  case "$FIRST" in
    M) info "Model number starts with M: originally sold new at retail";;
    F) warn "Model number starts with F: Apple refurbished unit (not necessarily bad, but price should reflect it)";;
    N) warn "Model number starts with N: replacement unit issued by Apple service";;
    P) info "Model number starts with P: personalized (engraved) unit";;
    Z) info "Model number starts with Z: custom build-to-order configuration";;
  esac
  REGION=$(echo "$MODEL_NUM" | grep -oE '[A-Z]{1,2}/A$')
  case "$REGION" in
    VN/A) info "Region VN/A: official Vietnam-market unit (chinh hang)";;
    LL/A) info "Region LL/A: USA-market unit (likely imported / xach tay)";;
    J/A)  info "Region J/A: Japan-market unit - check keyboard layout (may be JIS)";;
    CH/A) info "Region CH/A: mainland China-market unit";;
    "")   ;;
    *)    info "Region code $REGION: not a Vietnam-market unit (imported). Check keyboard layout and warranty.";;
  esac
fi

# =============================================================================
section "2. Activation Lock / Find My"
# =============================================================================
ALOCK=$(get "Activation Lock Status" "$HW")
info "Activation Lock Status: ${ALOCK:-unknown}"
case "$ALOCK" in
  Disabled) pass "Activation Lock is disabled";;
  Enabled)  fail "Activation Lock is ENABLED - the Mac is tied to an Apple ID. The seller must sign out of their Apple ID and turn off Find My before you buy";;
  *)        warn "Could not read Activation Lock status - check System Report > Hardware manually";;
esac

if nvram fmm-mobileme-token-FMM >/dev/null 2>&1; then
  warn "Find My Mac token is present in NVRAM (Find My is or was enabled on this Mac)"
else
  pass "No Find My Mac token in NVRAM"
fi

# =============================================================================
section "3. MDM / corporate management"
# =============================================================================
ENR=$(profiles status -type enrollment 2>&1)
echo "$ENR" | sed 's/^/         /'
if echo "$ENR" | grep -qi "Enrolled via DEP: Yes"; then
  fail "Mac is enrolled via Automated Device Enrollment (DEP) - it belongs to an organization"
elif echo "$ENR" | grep -qi "MDM enrollment: Yes"; then
  fail "Mac is currently enrolled in an MDM (remote management)"
else
  pass "Not currently enrolled in MDM"
fi

if [ $IS_ROOT -eq 1 ]; then
  info "Asking Apple's servers whether this serial is assigned to an organization..."
  DEP=$(profiles show -type enrollment 2>&1)
  echo "$DEP" | sed 's/^/         /' | head -20
  if echo "$DEP" | grep -qiE "not DEP enabled|Client is not"; then
    pass "Serial is NOT assigned to any organization in Apple Business/School Manager"
  elif echo "$DEP" | grep -qiE "ConfigurationURL|OrganizationName|IsMandatory|CloudConfig"; then
    fail "Serial IS assigned to an organization - after erase it will force 'Remote Management'. Do not buy unless the organization releases it"
  elif echo "$DEP" | grep -qiE "network|offline|could not|timed out|rate"; then
    warn "Could not reach Apple's servers - connect to the internet and re-run"
  else
    warn "Unclear result from Apple's enrollment server - read the output above"
  fi
else
  warn "Skipped Apple server MDM-assignment check (needs sudo)"
fi

PROFILES=$(profiles list -all 2>/dev/null)
if echo "$PROFILES" | grep -qi "There are no configuration profiles"; then
  pass "No configuration profiles installed"
elif [ -n "$PROFILES" ]; then
  echo "$PROFILES" | sed 's/^/         /' | head -20
  warn "Configuration profiles are installed - review them in System Settings > General > Device Management"
fi

# =============================================================================
section "4. Battery"
# =============================================================================
PWR=$(system_profiler SPPowerDataType 2>/dev/null)
BATT_SERIAL=$(get "Serial Number" "$PWR")
CYCLES=$(get "Cycle Count" "$PWR")
info "Battery serial:   ${BATT_SERIAL:-n/a}"
COND=$(get "Condition" "$PWR")
MAXCAP=$(get "Maximum Capacity" "$PWR" | tr -d '%')
info "Cycle count:      ${CYCLES:-n/a}  (Apple rates these batteries for 1000 cycles)"
info "Condition:        ${COND:-n/a}"
info "Maximum capacity: ${MAXCAP:-n/a}%"

if [ -n "$CYCLES" ]; then
  if   [ "$CYCLES" -le 100 ]; then pass "Battery cycle count is low ($CYCLES)"
  elif [ "$CYCLES" -le 300 ]; then warn "Battery cycle count is $CYCLES - moderate use for a late-2024 machine"
  else                             fail "Battery cycle count is high ($CYCLES) for an M4 Pro (released Nov 2024)"
  fi
fi
case "$COND" in
  Normal) pass "Battery condition: Normal";;
  "")     warn "Battery condition unavailable";;
  *)      fail "Battery condition: $COND";;
esac
if [ -n "$MAXCAP" ]; then
  if   [ "$MAXCAP" -ge 90 ]; then pass "Battery maximum capacity ${MAXCAP}%"
  elif [ "$MAXCAP" -ge 80 ]; then warn "Battery maximum capacity ${MAXCAP}% - noticeably worn"
  else                            fail "Battery maximum capacity ${MAXCAP}% - below 80%, service recommended"
  fi
fi

CHARGER=$(echo "$PWR" | sed -n '/AC Charger Information/,/^$/p')
if echo "$CHARGER" | grep -q "Wattage"; then
  info "Charger connected: $(get "Wattage (W)" "$CHARGER") W  $(get "Name" "$CHARGER")"
else
  info "No charger connected - plug in the included charger to see its wattage"
fi

# =============================================================================
section "5. Storage (SSD)"
# =============================================================================
DISK=$(diskutil info disk0 2>/dev/null)
SIZE=$(get "Disk Size" "$DISK" | cut -d'(' -f1)
SMART=$(get "SMART Status" "$DISK")
NVME=$(system_profiler SPNVMeDataType 2>/dev/null)
SSD_MODEL=$(get "Model" "$NVME")
SSD_SERIAL=$(get "Serial Number" "$NVME")
SSD_BYTES=$(echo "$DISK" | grep -m1 "Disk Size" | grep -oE '\(([0-9]+) Bytes\)' | grep -oE '[0-9]+')
info "Internal SSD size: $SIZE"
info "SSD model: ${SSD_MODEL:-n/a}   SSD serial: ${SSD_SERIAL:-n/a}"
case "$SMART" in
  Verified) pass "SSD SMART status: Verified";;
  "")       warn "SSD SMART status unavailable";;
  *)        fail "SSD SMART status: $SMART";;
esac

if command -v smartctl >/dev/null 2>&1; then
  SM=$(smartctl -a disk0 2>/dev/null)
  USED=$(echo "$SM" | grep -m1 "Percentage Used" | awk -F: '{gsub(/[ %]/,"",$2); print $2}')
  WRITTEN=$(echo "$SM" | grep -m1 "Data Units Written" | sed 's/.*\[\(.*\)\].*/\1/')
  MEDIA_ERR=$(echo "$SM" | grep -m1 "Media and Data Integrity Errors" | awk -F: '{gsub(/ /,"",$2); print $2}')
  info "SSD wear: ${USED:-n/a}%   Data written: ${WRITTEN:-n/a}   Media errors: ${MEDIA_ERR:-n/a}"
  [ -n "$USED" ] && { [ "$USED" -le 5 ] && pass "SSD wear ${USED}%" || warn "SSD wear ${USED}%"; }
  [ -n "$MEDIA_ERR" ] && { [ "$MEDIA_ERR" = "0" ] && pass "No SSD media errors" || fail "SSD reports $MEDIA_ERR media/integrity errors"; }
else
  info "For SSD wear details install smartmontools:  brew install smartmontools"
fi

# =============================================================================
section "6. Crash / kernel panic history"
# =============================================================================
PANIC_ALL=$(find /Library/Logs/DiagnosticReports -name "*.panic" 2>/dev/null | wc -l | tr -d ' ')
PANIC_90=$(find /Library/Logs/DiagnosticReports -name "*.panic" -mtime -90 2>/dev/null | wc -l | tr -d ' ')
info "Kernel panics logged: $PANIC_ALL total, $PANIC_90 in last 90 days"
info "(Logs are wiped by an erase, so 0 on a freshly reset Mac proves little.)"
if   [ "$PANIC_90" -eq 0 ]; then pass "No recent kernel panics"
elif [ "$PANIC_90" -le 2 ]; then warn "$PANIC_90 kernel panic(s) in the last 90 days"
else                             fail "$PANIC_90 kernel panics in the last 90 days - possible hardware fault"
fi

# =============================================================================
section "7. Security / leftover setup"
# =============================================================================
SIP=$(csrutil status 2>/dev/null)
echo "$SIP" | grep -q "enabled" && pass "System Integrity Protection enabled" || warn "System Integrity Protection is not fully enabled: $SIP"

spctl --status 2>/dev/null | grep -q "enabled" && pass "Gatekeeper enabled" || warn "Gatekeeper is disabled"

info "FileVault: $(fdesetup status 2>/dev/null | head -1)"

USERS=$(dscl . list /Users 2>/dev/null | grep -v '^_' | grep -vE '^(daemon|nobody|root)$')
NUSERS=$(echo "$USERS" | grep -c .)
info "User accounts: $(echo $USERS)"
[ "$NUSERS" -gt 1 ] && warn "More than one user account - seller's account may still be on the Mac (erase it before use)"

# =============================================================================
section "8. Components present"
# =============================================================================
system_profiler SPCameraDataType 2>/dev/null | grep -q "Model ID\|FaceTime\|Camera" && pass "Camera detected" || fail "No camera detected"
system_profiler SPAirPortDataType 2>/dev/null | grep -qi "Card Type\|Interfaces" && pass "Wi-Fi hardware detected" || fail "No Wi-Fi hardware detected"
system_profiler SPBluetoothDataType 2>/dev/null | grep -qi "Address\|Chipset" && pass "Bluetooth detected" || fail "No Bluetooth detected"
DISP=$(system_profiler SPDisplaysDataType 2>/dev/null | grep -m1 "Resolution" | sed 's/^[^:]*: *//')
info "Built-in display resolution: ${DISP:-n/a}"
command -v bioutil >/dev/null 2>&1 && info "Touch ID: $(bioutil -r -s 2>/dev/null | grep -i "biometrics" | head -1 | sed 's/^ *//')"

# =============================================================================
section "9. Declared (listing) vs actual"
# =============================================================================
TABLE=""
row() { TABLE="${TABLE}$(printf '  %-18s %-22s %-22s %s' "$1" "$2" "$3" "$4")"$'\n'; }
lc() { echo "$1" | tr '[:upper:]' '[:lower:]' | sed 's/^ *//;s/ *$//'; }

# Аргументы compare — название, ожидаемое значение, фактическое значение и пояснение
check_eq() {
  [ -z "$2" ] && return
  if [ "$(lc "$2")" = "$(lc "$3")" ]; then
    row "$1" "$2" "${3:-n/a}" "${G}match${N}"
  else
    row "$1" "$2" "${3:-n/a}" "${R}DIFFERS${N}"
    fail "$1 differs from listing: declared '$2', actual '${3:-n/a}'. $4"
  fi
}

check_eq "Chip"         "Apple $EXPECT_CHIP" "$CHIP"   "Not the Mac that was advertised."
check_eq "CPU cores"    "$EXPECT_CPU_CORES"  "$CPU_N"  "Lower-tier chip than advertised."
check_eq "GPU cores"    "$EXPECT_GPU_CORES"  "$GPU_N"  "Lower-tier chip than advertised."
check_eq "Memory (GB)"  "$EXPECT_MEMORY_GB"  "$MEM_N"  "Different memory configuration than advertised."
check_eq "SSD model"    "$EXPECT_SSD_MODEL"  "$SSD_MODEL"  "Different SSD than in the listing screenshots."
check_eq "SSD serial"   "$EXPECT_SSD_SERIAL" "$SSD_SERIAL" "Screenshots were taken on a DIFFERENT Mac, or the logic board was replaced."
check_eq "Battery serial" "$EXPECT_BATTERY_SERIAL" "$BATT_SERIAL" "Battery was replaced, or screenshots were taken on a different Mac."
check_eq "Battery cond." "$EXPECT_BATTERY_CONDITION" "$COND" ""
check_eq "SMART status" "$EXPECT_SMART" "$SMART" ""

# Объём SSD на 512 ГБ в macOS составляет около 500 ГБ (примерно 97,7 % от заявленного)
if [ -n "$EXPECT_SSD_GB" ]; then
  ACT_GB=$(awk -v b="${SSD_BYTES:-0}" 'BEGIN{printf "%.2f", b/1e9}')
  if awk -v a="$ACT_GB" -v e="$EXPECT_SSD_GB" 'BEGIN{r=a/e; exit !(r>=0.95 && r<=1.01)}'; then
    row "SSD size (GB)" "$EXPECT_SSD_GB" "$ACT_GB" "${G}match${N}"
  else
    row "SSD size (GB)" "$EXPECT_SSD_GB" "$ACT_GB" "${R}DIFFERS${N}"
    fail "SSD size differs from listing: declared $EXPECT_SSD_GB GB, actual $ACT_GB GB"
  fi
fi

# Экран
if [ -n "$EXPECT_DISPLAY" ]; then
  if echo "$DISP" | grep -q "$EXPECT_DISPLAY"; then
    row "Display" "$EXPECT_DISPLAY" "$DISP" "${G}match${N}"
  else
    row "Display" "$EXPECT_DISPLAY" "${DISP:-n/a}" "${R}DIFFERS${N}"
    fail "Display resolution differs: declared '$EXPECT_DISPLAY', actual '${DISP:-n/a}' (different model or replaced screen)"
  fi
fi

# Число циклов только растёт. Меньшее значение может указывать на замену аккумулятора или другой Mac.
if [ -n "$EXPECT_BATTERY_CYCLES" ] && [ -n "$CYCLES" ]; then
  MAXC=$((EXPECT_BATTERY_CYCLES + EXPECT_BATTERY_CYCLES_SLACK))
  if [ "$CYCLES" -lt "$EXPECT_BATTERY_CYCLES" ]; then
    row "Battery cycles" "$EXPECT_BATTERY_CYCLES" "$CYCLES" "${R}LOWER${N}"
    fail "Battery cycles ($CYCLES) are LOWER than in the listing ($EXPECT_BATTERY_CYCLES) - impossible on the same battery: replaced battery or different Mac"
  elif [ "$CYCLES" -le "$MAXC" ]; then
    row "Battery cycles" "$EXPECT_BATTERY_CYCLES" "$CYCLES" "${G}match${N}"
  else
    row "Battery cycles" "$EXPECT_BATTERY_CYCLES" "$CYCLES" "${Y}higher${N}"
    warn "Battery cycles ($CYCLES) are well above the listing ($EXPECT_BATTERY_CYCLES) - Mac was used a lot since, or listing is old"
  fi
fi

# Максимальная ёмкость может снизиться примерно на 1 % за несколько недель. Большее снижение считаем отклонением.
if [ -n "$EXPECT_BATTERY_MAXCAP" ] && [ -n "$MAXCAP" ]; then
  if [ "$MAXCAP" -ge $((EXPECT_BATTERY_MAXCAP - 1)) ]; then
    row "Battery max cap." "${EXPECT_BATTERY_MAXCAP}%" "${MAXCAP}%" "${G}match${N}"
  else
    row "Battery max cap." "${EXPECT_BATTERY_MAXCAP}%" "${MAXCAP}%" "${R}DIFFERS${N}"
    fail "Battery maximum capacity ${MAXCAP}% is lower than declared ${EXPECT_BATTERY_MAXCAP}%"
  fi
fi

echo
printf '  %-18s %-22s %-22s %s\n' "ITEM" "DECLARED" "ACTUAL" "RESULT"
printf "%s" "$TABLE"
echo "$TABLE" | grep -qE "DIFFERS|LOWER|higher" || pass "Everything checked matches the seller's listing"

# =============================================================================
if [ $STRESS -eq 1 ]; then
section "10. CPU stress test (2 minutes)"
# =============================================================================
  NCPU=$(sysctl -n hw.ncpu)
  info "Loading all $NCPU cores for 120 s. Fans should spin up; the Mac must not crash or shut down."
  PIDS=""
  for i in $(seq 1 "$NCPU"); do yes > /dev/null & PIDS="$PIDS $!"; done
  trap 'kill $PIDS 2>/dev/null' EXIT INT TERM
  for t in 30 60 90 120; do
    sleep 30
    if [ $IS_ROOT -eq 1 ]; then
      P=$(powermetrics --samplers thermal -n 1 -i 1000 2>/dev/null | grep -i "pressure level" | sed 's/^ *//')
      info "${t}s: ${P:-thermal data n/a}"
    else
      info "${t}s: still running (run with sudo to see thermal pressure)"
    fi
  done
  kill $PIDS 2>/dev/null; trap - EXIT INT TERM
  pass "Survived 2-minute full CPU load"
  info "'Heavy' or 'Critical' thermal pressure within 2 minutes can mean a fan or cooling problem."
fi

# =============================================================================
section "SUMMARY"
# =============================================================================
printf "%s" "$SUMMARY"
echo
if [ $FAILS -gt 0 ]; then
  echo "${R}${B}$FAILS critical issue(s) found.${N} Resolve every FAIL before buying."
elif [ $WARNS -gt 0 ]; then
  echo "${Y}${B}No critical issues, $WARNS warning(s).${N} Review the WARN lines."
else
  echo "${G}${B}No issues found by the software checks.${N}"
fi
cat <<EOF

Still check by hand:
  - Serial $SERIAL matches the bottom case and the box; check it at https://checkcoverage.apple.com
  - Apple Diagnostics: shut down, hold the power button until "Loading startup options", then press Cmd+D
  - Screen (dead pixels, bright spots), keyboard keys, trackpad click, speakers, mic, every USB-C/HDMI/SD/MagSafe port
  - Case: dents, bent corners, screws that look tampered with, signs of liquid
  - Best final test: seller signs out of Apple ID, then erases the Mac
    (General > Transfer or Reset > Erase All Content and Settings).
    Setup must NOT ask for an Apple ID password or show "Remote Management".
EOF
