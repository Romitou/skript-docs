#!/bin/sh
# Entrypoint of the extractor image: starts a fresh server in /work (a tmpfs, the image itself
# being read-only) with the jars of /input (the add-on, and the plugins it depends on), lets the
# exporter write /output/export.json, then what the add-on makes of its own examples
# (/output/examples.json), and stops. SKMC_EXPORT_TARGET names the add-on's plugin, or is "Skript"
# for Skript's own documentation: no jar then, nothing but the export, and Skript registers the
# syntaxes of all its hooks (Vault, WorldGuard...) without their plugins, as for its official
# documentation.
set -eu

if [ -z "${SKMC_EXPORT_TARGET:-}" ]; then
    echo "SKMC_EXPORT_TARGET is not set" >&2
    exit 2
fi
work="${SKMC_WORK_DIR:-/work}"
mkdir -p "$work/plugins"

# The large read-only parts (patched server, libraries) are linked, the rest copied.
for entry in /opt/server/* /opt/server/.[!.]*; do
    [ -e "$entry" ] || continue
    name="$(basename "$entry")"
    case "$name" in
        cache|libraries|versions|paper.jar) ln -sfn "$entry" "$work/$name" ;;
        plugins) cp -R "$entry/." "$work/plugins/" ;;
        *) cp -R "$entry" "$work/$name" ;;
    esac
done
# Libraries of plugin.yml, downloaded beforehand by the scanner (scanner/libraries.go) into a Maven
# local repository: merged into a writable copy of the server's own, which Paper resolves from.
if [ -d /input/libraries ]; then
    rm -f "$work/libraries"
    cp -R /opt/server/libraries "$work/libraries"
    cp -R /input/libraries/. "$work/libraries/"
    # Without Maven's record of the repository a file came from, any repository's request finds it:
    # a plugin's own loader may name another one than Paper's "central".
    find "$work/libraries" -name _remote.repositories -delete
fi

# Files the dependencies would download when they start (deps.json, files), under plugins/.
if [ -d /input/files/plugins ]; then
    cp -R /input/files/plugins/. "$work/plugins/"
fi

skript=0
jvm_flags=""
if [ "$(printf '%s' "$SKMC_EXPORT_TARGET" | tr '[:upper:]' '[:lower:]')" = "skript" ]; then
    skript=1
    # Skript forces its hooks only when a documentation template folder exists: an empty one.
    mkdir -p "$work/skmc-docs-templates"
    export SKRIPT_DOCS_TEMPLATE_DIR="$work/skmc-docs-templates"
    jvm_flags="-Dskript.forceregisterhooks=true"
fi

found=0
for jar in /input/*.jar; do
    [ -e "$jar" ] || continue
    cp "$jar" "$work/plugins/"
    found=1
done
if [ "$found" -eq 0 ] && [ "$skript" -eq 0 ]; then
    echo "No jar in /input" >&2
    exit 2
fi

cd "$work"
status=0
# shellcheck disable=SC2086 # jvm_flags holds whole flags
java -Xms256M -Xmx"${SKMC_HEAP:-1G}" -XX:+UseSerialGC -Dcom.mojang.eula.agree=true $jvm_flags \
    -Dpaper.disableChannelLimit=true -DPaper.IgnoreJavaVersion=true -jar paper.jar --nogui </dev/null || status=$?

output="${SKMC_EXPORT_OUTPUT:-/output/export.json}"
if [ ! -s "$output" ]; then
    echo "The server stopped (exit code $status) without writing $output" >&2
    exit 3
fi
exit 0
