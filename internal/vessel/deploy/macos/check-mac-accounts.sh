#!/bin/sh
# VINT-C5CR1: read-only installer check of the existing uwvessel and uwjob macOS
# accounts. Arguments: the service UID, then the job UID, each a distinct canonical
# positive decimal. It creates and changes nothing and prints nothing. Exit 0 when both
# accounts match, otherwise exit 1. It does not provision accounts or check privilege
# policy.
set -eu
LC_ALL=C
export LC_ALL

fail() {
	exit 1
}

check_uid() {
	case $1 in
	'' | *[!0-9]* | 0*) fail ;;
	esac
}

require_non_admin() {
	groups=$( /usr/bin/id -Gn "$1" 2>/dev/null ) || fail
	[ -n "$groups" ] || fail
	case " $groups " in
	*" admin "*) fail ;;
	esac
}

# check_account NAME UID: NAME is a fixed literal, UID its expected number.
check_account() {
	name=$1
	uid=$2
	v=$( /usr/bin/id -u "$name" 2>/dev/null ) || fail
	[ "$v" = "$uid" ] || fail
	v=$( /usr/bin/id -g "$name" 2>/dev/null ) || fail
	[ "$v" = "$uid" ] || fail
	v=$( /usr/bin/id -gn "$name" 2>/dev/null ) || fail
	[ "$v" = "$name" ] || fail
	require_non_admin "$name"
	v=$( /usr/bin/dscl . -read "/Users/$name" UniqueID 2>/dev/null ) || fail
	[ "$v" = "UniqueID: $uid" ] || fail
	v=$( /usr/bin/dscl . -read "/Users/$name" PrimaryGroupID 2>/dev/null ) || fail
	[ "$v" = "PrimaryGroupID: $uid" ] || fail
	v=$( /usr/bin/dscl . -read "/Users/$name" IsHidden 2>/dev/null ) || fail
	[ "$v" = "dsAttrTypeNative:IsHidden: 1" ] || fail
	v=$( /usr/bin/dscl . -read "/Users/$name" UserShell 2>/dev/null ) || fail
	[ "$v" = "UserShell: /usr/bin/false" ] || fail
	v=$( /usr/bin/dscl . -read "/Users/$name" NFSHomeDirectory 2>/dev/null ) || fail
	[ "$v" = "NFSHomeDirectory: /var/empty" ] || fail
}

[ "$#" -eq 2 ] || fail
check_uid "$1"
check_uid "$2"
if [ "$1" = "$2" ]; then
	fail
fi
check_account uwvessel "$1"
check_account uwjob "$2"
exit 0
