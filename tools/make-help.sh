#!/usr/bin/env bash
set -eu

MAKEFILE="${1:-Makefile}"
SERVICES="${SERVICES:-identity housing}"
TOPIC="${TOPIC:-${topic:-}}"

# Page like a manual when interactive (Enter/Space/arrows, q to quit).
# Re-exec once under the pager; the inner run sees _CAMPUS_HELP_PAGED=1 so it
# prints instead of paging again. stdout is a pipe in the inner run, so color
# detection below also honors the flag to keep ANSI colors for less -R.
if [ -t 1 ] && [ -z "${_CAMPUS_HELP_PAGED:-}" ] && [ -z "${NO_PAGER:-}" ]; then
	_pager="${PAGER:-less -R}"
	if command -v ${_pager%% *} >/dev/null 2>&1; then
		_CAMPUS_HELP_PAGED=1 "$0" "$@" | ${_pager}
		exit "${PIPESTATUS[0]}"
	fi
fi

if { [ -t 1 ] || [ -n "${_CAMPUS_HELP_PAGED:-}" ]; } && [ -z "${NO_COLOR:-}" ]; then
	B=$'\033[1m'; D=$'\033[2m'; R=$'\033[0m'
	C=$'\033[36m'; G=$'\033[32m'; Y=$'\033[33m'; M=$'\033[35m'
	E=$'\033[32m' # examples: green (widely supported)
else
	B=""; D=""; R=""; C=""; G=""; Y=""; M=""; E=""
fi

hr() { printf "  %b─────────────────────────────────────────────────────────────────────%b\n" "$D" "$R"; }
section() { printf "\n  %b%s%b\n" "${B}${Y}" "$1" "$R"; hr; }

examples_for() {
	case "$1" in
		help)
			printf '%s\n' "make" "make help" "make help topic=up" "make help topic=migrate" ;;
		env)
			printf '%s\n' "make env" ;;
		env-check)
			printf '%s\n' "make env-check" ;;
		secrets)
			printf '%s\n' "make secrets" "make secrets JWT_BITS=4096" ;;
		secrets-check)
			printf '%s\n' "make secrets-check" ;;
		secrets-clean)
			printf '%s\n' "make secrets-clean" ;;
		build)
			printf '%s\n' "make build" "make build profile=identity" "make build profile=housing" ;;
		up)
			printf '%s\n' "make up" "make up profile=identity" "make up profile=identity build=1" ;;
		down)
			printf '%s\n' "make down" "make down profile=identity" "make down profile=identity volumes=1" "make down profile=identity images=1" "make down profile=identity volumes=1 images=1" ;;
		logs)
			printf '%s\n' "make logs" "make logs profile=identity" "make logs profile=identity s=identity" "make logs profile=identity s=identity tail=200" ;;
		ps)
			printf '%s\n' "make ps" "make ps profile=identity" ;;
		shell)
			printf '%s\n' "make shell s=postgres" "make shell s=identity profile=identity" "make shell s=identity profile=identity cmd=bash" ;;
		restart)
			printf '%s\n' "make restart profile=identity" "make restart profile=identity s=identity" ;;
		run)
			printf '%s\n' "make run s=postgres cmd=\"psql --version\"" "make run profile=identity s=identity cmd=\"sh -lc 'echo hi'\"" ;;
		test)
			printf '%s\n' "make test" "make test target=go" "make test target=ts" "make test target=gateway" "make test target=platform" "make test target=identity" "make test target=housing" ;;
		e2e-housing)
			printf '%s\n' "make e2e-housing" ;;
		gen)
			printf '%s\n' "make gen target=all" "make gen target=go" "make gen target=go service=identity" "make gen target=ts service=identity" "make gen target=proto" "make gen target=go check=1" "make gen target=proto check=1 lint=1 breaking=1" ;;
		lint)
			printf '%s\n' "make lint" ;;
		audit)
			printf '%s\n' "make audit" "make audit AUDIT_ARGS=--strict" ;;
		docs)
			printf '%s\n' "make docs" "make docs mode=build" ;;
		migrate)
			printf '%s\n' "make migrate service=identity action=up" "make migrate service=housing action=up" "make migrate service=identity action=down step=1" "make migrate service=identity action=version" ;;
		seed)
			printf '%s\n' "make seed service=identity" "make seed service=housing" "make seed service=assignments" ;;
		seed-docker)
			printf '%s\n' "make seed-docker service=identity" "make seed-docker service=housing" ;;
		db)
			printf '%s\n' "make db service=identity" "make db service=housing" "make db action=dbs" "make db service=identity action=tables" "make db service=identity action=describe table=users" "make db service=identity action=query query='SELECT * FROM users LIMIT 10;'" ;;
		scheduler)
			printf '%s\n' "make scheduler mode=dry" "make scheduler mode=write SUPERVISOR_ID=123" "make scheduler mode=daemon SUPERVISOR_ID=123" "make scheduler mode=dry CAMPUS=rabat NMAX=10" ;;
		*)
			printf '%s\n' "make $1" ;;
	esac
}

print_target() {
	target="$1"; desc="$2"
	printf "      %b%-26s%b %s\n" "$C" "$target" "$R" "$desc"
	first=1
	while IFS= read -r ex; do
		if [ "$first" -eq 1 ]; then
			printf "      %b%-26s%b %b%s%b\n" "$D" "examples:" "$R" "$E" "$ex" "$R"
			first=0
		else
			printf "      %b%-26s%b %b%s%b\n" "" "" "$E" "$ex" "$R"
		fi
	done < <(examples_for "$target")
	printf "\n"
}

print_banner() {
	printf "\n"
	printf "  %b██████╗  █████╗ ███╗   ███╗██████╗ ██╗   ██╗███████╗     ██╗ ██╗   %b\n" "${B}${C}" "$R"
	printf "  %b██╔════╝██╔══██╗████╗ ████║██╔══██╗██║   ██║██╔════╝     ██║ ██║   %b\n" "${B}${C}" "$R"
	printf "  %b██║     ███████║██╔████╔██║██████╔╝██║   ██║███████╗  ███████████╗ %b\n" "${B}${C}" "$R"
	printf "  %b██║     ██╔══██║██║╚██╔╝██║██╔═══╝ ██║   ██║╚════██║  ╚══██╔═██╔══╝ %b\n" "${B}${C}" "$R"
	printf "  %b╚██████╗██║  ██║██║ ╚═╝ ██║██║     ╚██████╔╝███████║     ██║ ██║   %b\n" "${B}${C}" "$R"
	printf "  %b ╚═════╝╚═╝  ╚═╝╚═╝     ╚═╝╚═╝      ╚═════╝ ╚══════╝     ╚═╝ ╚═╝   %b\n" "${B}${C}" "$R"
	printf "\n  %bThe campus backend, one make away.%b  %b(services: %s)%b\n" "$B" "$R" "$D" "$SERVICES" "$R"
	printf "  %bUsage:%b make %b<target>%b [VAR=value ...]    %brun bare \`make\` to see this%b\n" "$D" "$R" "$G" "$R" "$D" "$R"
	printf "  %bStyle:%b one rule per domain, arguments via vars %b(make migrate service=identity action=up)%b\n" "$D" "$R" "$D" "$R"
}

# Targeted help: make help topic=up
if [ -n "$TOPIC" ] && [ "$TOPIC" != "all" ]; then
	found=0
	while IFS= read -r line; do
		case "$line" in
			*:*##*)
				target="${line%%:*}"
				desc="${line#*##}"; desc="${desc# }"
				if [ "$target" = "$TOPIC" ]; then
					print_banner
					section "Help: $TOPIC"
					print_target "$target" "$desc"
					found=1
					break
				fi
				;;
		esac
	done < "$MAKEFILE"
	if [ "$found" -eq 0 ]; then
		echo "unknown help topic='$TOPIC'"
		echo "available targets:"
		awk -F: '/^[a-zA-Z0-9_.-]+:.*##/ {print "  - " $1}' "$MAKEFILE"
		exit 1
	fi
	exit 0
fi

print_banner
section "Targets (all, with examples)"
while IFS= read -r line; do
	case "$line" in
		"##@"*)
			name="${line###@ }"
			[ "$name" = "Getting started" ] && continue
			printf "\n    %b%s%b\n" "${B}${M}" "$name" "$R"
			;;
		*:*##*)
			target="${line%%:*}"
			desc="${line#*##}"; desc="${desc# }"
			print_target "$target" "$desc"
			;;
	esac
done < "$MAKEFILE"
printf "\n  %bTip:%b %bmake help topic=up%b (or any target name) for focused help.\n\n" "$D" "$R" "$C" "$R"
