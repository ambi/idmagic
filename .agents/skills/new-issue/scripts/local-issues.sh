#!/bin/sh
# ローカル issue の一覧と形式の検査。書式は ../references/local-issue.md と issue-body.md が定める。
set -eu

usage() {
  cat >&2 <<'EOF'
使い方: local-issues.sh [-d <置き場所>] <コマンド>
  ready       着手できる issue を p0、next、残りの優先度の順に表示する
  show <番号>  親、子、blocked by、blocking を表示する
  check       形式の問題を報告する。問題があれば終了コード 1
置き場所を省くと、主作業ツリーの issues/ を使う。
EOF
  exit 2
}

dir=
if [ "${1-}" = -d ]; then
  [ $# -ge 2 ] || usage
  dir=$2
  shift 2
fi
command=${1-}
number=
case $command in
  ready | check) [ $# -eq 1 ] || usage ;;
  show)
    [ $# -eq 2 ] || usage
    number=${2#issue-}
    case $number in '' | *[!0-9]*) usage ;; esac
    ;;
  *) usage ;;
esac

if [ -z "$dir" ]; then
  # 追加の worktree からも同じ記録を使う。先頭の行が主作業ツリーである。
  top=$(git worktree list --porcelain 2>/dev/null | sed -n '1s/^worktree //p')
  dir=${top:-$PWD}/issues
fi

set --
for file in "$dir"/open/*.md "$dir"/closed/*.md "$dir"/drafts/*.md; do
  case ${file##*/} in
    issue-[0-9]*.md) [ -f "$file" ] && set -- "$@" "$file" ;;
  esac
done
# 記録がなくても awk が標準入力を待たないようにする
set -- "$@" /dev/null

LC_ALL=C awk -v command="$command" -v target="$number" -v root="$dir" '
function trim(s) { sub(/^[ \t]+/, "", s); sub(/[ \t\r]+$/, "", s); return s }
function ref_number(ref) {
  if (ref !~ /^issue-[0-9]+$/) return ""
  sub(/^issue-/, "", ref)
  return ref + 0
}
function add_refs(i, value,    parts, n, k, item) {
  gsub(/[][\047"]/, "", value)
  n = split(value, parts, ",")
  for (k = 1; k <= n; k++) {
    item = trim(parts[k])
    if (item != "") blocked[i, ++blocked_count[i]] = item
  }
}
function report(i, message) { print path[i] ": " message; problems++ }
function label_of(n,    i) {
  if (!(n in first)) return "issue-" n " (ない)"
  i = first[n]
  return "issue-" n " (" state_of(i) ")"
}
function state_of(i) {
  if (place[i] == "drafts") return url[i] != "" ? "起票済み" : "下書き"
  if (url[i] != "") return url[i]
  return status[i] != "" ? status[i] : "状態なし"
}
function ref_label(ref,    n) { n = ref_number(ref); return n == "" ? ref : label_of(n) }
function join(list, value) { return list == "" ? value : list ", " value }
# 表示の順序。p0、next、p1、p2、p3、優先度なし
function rank(i) {
  if (priority[i] == "p0") return 1
  if (next_up[i]) return 2
  return priority[i] == "" ? 6 : substr(priority[i], 2) + 2
}
function line_of(i) { return "issue-" num[i] "  " (priority[i] == "" ? "--" : priority[i]) (next_up[i] ? " next" : "") "  " title[i] "  (" path[i] ")" }

BEGIN {
  for (a = 1; a < ARGC; a++) {
    file = ARGV[a]
    if (file == "/dev/null") continue
    i = ++count
    index_of[file] = i
    path[i] = substr(file, length(root) + 2)
    place[i] = path[i]; sub(/\/.*/, "", place[i])
    name = path[i]; sub(/.*\//, "", name); sub(/^issue-/, "", name)
    match(name, /^[0-9]+/)
    num[i] = substr(name, 1, RLENGTH) + 0
    if (!(num[i] in first)) first[num[i]] = i
    else duplicate[num[i]] = duplicate[num[i]] " " path[i]
    if (num[i] > max) max = num[i]
  }
}

FNR == 1 {
  i = index_of[FILENAME]
  front = 0; fence = ""; section = ""; list_key = ""
  if (trim($0) == "---") { front = 1; next }
}
front == 1 {
  line = trim($0)
  if (line == "---") { front = 2; closed_front[i] = 1; next }
  if (list_key == "blocked-by" && line ~ /^- /) { add_refs(i, substr(line, 3)); next }
  list_key = ""
  if (!match(line, /^[a-z-]+:/)) next
  key = substr(line, 1, RLENGTH - 1)
  value = trim(substr(line, RLENGTH + 1))
  if (key == "title") title[i] = value
  else if (key == "status") status[i] = value
  else if (key == "parent") parent[i] = value
  else if (key == "issue-url") url[i] = value
  else if (key == "blocked-by") { list_key = key; add_refs(i, value) }
  else if (key == "labels") {
    if (match(value, /priority:p[0-3]/)) priority[i] = substr(value, RSTART + 9, 2)
    if (value ~ /(^|[^a-z:-])next([^a-z:-]|$)/) next_up[i] = 1
    if (match(value, /kind:[a-z]+/)) kind[i] = substr(value, RSTART + 5, RLENGTH - 5)
  }
  next
}
{
  line = trim($0)
  # コードブロックの中の見出しとチェックボックスは数えない
  if (match(line, /^(```+|~~~+)/)) {
    mark = substr(line, 1, RLENGTH)
    if (fence == "") fence = mark
    else if (index(mark, fence) == 1) fence = ""
    next
  }
  if (fence != "") next
  if (line ~ /^## /) { section = trim(substr(line, 4)); heading[i, section] = 1; next }
  if (line ~ /^- \[ \]/ && section == "完了チェックリスト") unchecked[i] = 1
}

function do_ready(    p, n, i, k, ref, m, d, waiting, reason, found, pending) {
  for (p = 1; p <= 6; p++) for (n = 0; n <= max; n++) {
    if (!(n in first)) continue
    i = first[n]
    if (rank(i) != p || place[i] != "open" || status[i] != "ready" || url[i] != "") continue
    waiting = 0; reason = ""
    for (k = 1; k <= blocked_count[i]; k++) {
      ref = blocked[i, k]
      m = ref_number(ref)
      if (m == "") reason = join(reason, ref " の状態を確かめる")
      else if (!(m in first)) reason = join(reason, ref " がない")
      else {
        d = first[m]
        if (url[d] != "") reason = join(reason, url[d] " の状態を確かめる")
        else if (status[d] == "done") continue
        else if (status[d] == "cancelled") reason = join(reason, ref " は取りやめ")
        else waiting = 1
      }
    }
    if (waiting) continue
    if (reason == "") { print line_of(i); found = 1 }
    else pending = pending line_of(i) "\n    " reason "\n"
  }
  if (!found) print "着手できる issue はない"
  if (pending != "") printf "\n要確認（依存先の状態が手元では決まらない）\n%s", pending
}

function do_show(    n, i, j, k, list) {
  n = target + 0
  if (!(n in first)) { print "issue-" n " がない"; return 1 }
  i = first[n]
  print "issue-" n "  " state_of(i) "  " title[i] "  (" path[i] ")"
  print "親: " (parent[i] == "" ? "なし" : ref_label(parent[i]))
  list = ""
  for (j = 1; j <= count; j++) if (ref_number(parent[j]) == n) list = join(list, label_of(num[j]))
  print "子: " (list == "" ? "なし" : list)
  list = ""
  for (k = 1; k <= blocked_count[i]; k++) list = join(list, ref_label(blocked[i, k]))
  print "blocked by: " (list == "" ? "なし" : list)
  list = ""
  for (j = 1; j <= count; j++)
    for (k = 1; k <= blocked_count[j]; k++)
      if (ref_number(blocked[j, k]) == n) list = join(list, label_of(num[j]))
  print "blocking: " (list == "" ? "なし" : list)
  return 0
}

function require(i, names,    list, n, k) {
  n = split(names, list, " ")
  for (k = 1; k <= n; k++) if (!((i, list[k]) in heading)) report(i, "節がない: " list[k])
}

function do_check(    i, k, m, n, s, p) {
  for (i = 1; i <= count; i++) {
    if (!closed_front[i]) { report(i, "メタデータがない"); continue }
    s = status[i]; p = place[i]
    if (p == "drafts") {
      if (s != "" && s != "writing") report(i, "下書きに status がある")
      if (url[i] != "") report(i, "起票済みの下書きが残っている")
    } else if (s !~ /^(writing|draft|ready|in-progress|waiting|done|cancelled)$/) {
      report(i, "status がないか、使えない値である: " s)
    } else if ((s == "done" || s == "cancelled") != (p == "closed")) {
      report(i, "status が " s " なのに " p "/ にある")
    }
    if (s == "done" && unchecked[i]) report(i, "done なのに未チェックの項目がある")
    if (parent[i] != "") {
      m = ref_number(parent[i])
      if (m != "" && !(m in first)) report(i, "parent の " parent[i] " がない")
    }
    for (k = 1; k <= blocked_count[i]; k++) {
      m = ref_number(blocked[i, k])
      if (m != "" && !(m in first)) report(i, "blocked-by の " blocked[i, k] " がない")
    }
    # 見出しは、これから使う記録だけを調べる。閉じた記録は書き換えない。
    if (s == "writing" || !(p == "open" || (p == "drafts" && url[i] == ""))) continue
    require(i, "概要 背景 完了チェックリスト 対象外 設計 未決定事項")
    if (kind[i] == "bugfix" || kind[i] == "feature") require(i, "現状 期待する状態")
    else if (kind[i] == "operations" || kind[i] == "infrastructure") require(i, "対象 時期")
    else if (kind[i] == "research") require(i, "問い 期限")
    else if (kind[i] == "docs") require(i, "読み手")
  }
  for (n = 0; n <= max; n++)
    if (n in duplicate) { print "issue-" n " が複数ある: " path[first[n]] duplicate[n]; problems++ }
  if (problems) return 1
  print "問題はない（" count + 0 " 件）"
  return 0
}

END {
  if (command == "ready") do_ready()
  else if (command == "show") exit do_show()
  else exit do_check()
}
' "$@"
