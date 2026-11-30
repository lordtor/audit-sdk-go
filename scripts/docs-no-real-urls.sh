#!/usr/bin/env bash
# Проверяет Markdown на реальные IPv4 и домены (docs/rules/10-universal/documentation.md §5).
# Список запрещённых доменов передаётся через DOCS_DENY_DOMAINS (через запятую);
# конкретные домены в скрипте не хардкодятся — реальные значения живут в CI.
set -euo pipefail

roots=("${@:-.}")
fail=0
ipv4='\b([0-9]{1,3}\.){3}[0-9]{1,3}\b'

while IFS= read -r -d '' f; do
  # IPv4: разрешены только loopback и неспецифический адрес.
  while IFS= read -r hit; do
    num=${hit%%:*}
    line=${hit#*:}
    ips=$(grep -oE "$ipv4" <<<"$line" | grep -vE '^(127\.0\.0\.1|0\.0\.0\.0)$' || true)
    if [ -n "$ips" ]; then
      echo "$f:$num: IPv4 $ips"
      fail=1
    fi
  done < <(grep -nE "$ipv4" "$f" || true)

  # Домены: список задаётся извне, в репозитории нет конкретных имён.
  IFS=',' read -ra domains <<<"${DOCS_DENY_DOMAINS:-}"
  for d in "${domains[@]}"; do
    [ -z "$d" ] && continue
    if grep -qF "$d" "$f"; then
      grep -nF "$d" "$f" | while IFS= read -r hit; do
        echo "$f:${hit%%:*}: домен $d"
      done
      fail=1
    fi
  done
done < <(find "${roots[@]}" -name '*.md' -not -path '*/node_modules/*' -print0)

exit "$fail"
