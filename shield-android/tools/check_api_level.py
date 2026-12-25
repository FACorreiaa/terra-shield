#!/usr/bin/env python3
"""Finds calls to Java or Android APIs newer than minSdk in compiled classes.

Android Lint's NewApi check does not look into the plain Kotlin modules, which compile against the JDK: a call such as
LocalDate.ofInstant (Android 14) builds and passes every JVM test, then ends the app on an older phone.

Usage: check_api_level.py <minSdk> <classes folder>...
The API list is the installed SDK's own, found through ANDROID_HOME or local.properties.
"""
import os
import re
import struct
import sys
import xml.etree.ElementTree as ElementTree
from pathlib import Path

PLATFORM = ("java/", "android/")
# What the compilers call for lambdas, string templates and `when`; the Android build rewrites them.
REWRITTEN = ("java/lang/invoke/", "java/lang/runtime/")


class Api:
    """The SDK's api-versions.xml: since which level a class or member exists."""

    def __init__(self, path):
        self.classes = {}
        for node in ElementTree.parse(path).getroot().iter("class"):
            since = int(node.get("since", "1").split(".")[0])
            members, parents = {}, []
            for child in node:
                level = int(child.get("since", str(since)).split(".")[0])
                if child.tag in ("extends", "implements"):
                    parents.append((child.get("name"), level))
                else:
                    members[child.get("name")] = max(since, level)
            self.classes[node.get("name")] = (since, members, parents)

    def since(self, owner, member=None):
        """The level [owner] or its [member] came with, its supertypes included; None if Android has no such thing."""
        if owner not in self.classes:
            return None
        since, members, parents = self.classes[owner]
        if member is None:
            return since
        found = [members[member]] if member in members else []
        for parent, level in parents:
            inherited = self.since(parent, member)
            if inherited is not None:
                found.append(max(inherited, level))
        return max(since, min(found)) if found else None


def references(data):
    """Every platform class, method and field a class file names, as (owner, member or None)."""
    count = struct.unpack(">H", data[8:10])[0]
    pool, at, index = {}, 10, 1
    while index < count:
        tag = data[at]
        if tag == 1:
            size = struct.unpack(">H", data[at + 1 : at + 3])[0]
            pool[index] = data[at + 3 : at + 3 + size].decode("utf-8", "replace")
            at += 3 + size
        elif tag in (7, 8, 16, 19, 20):
            pool[index] = (tag, struct.unpack(">H", data[at + 1 : at + 3])[0])
            at += 3
        elif tag == 15:
            at += 4
        elif tag in (3, 4, 9, 10, 11, 12, 17, 18):
            pool[index] = (tag, *struct.unpack(">HH", data[at + 1 : at + 5]))
            at += 5
        elif tag in (5, 6):
            at += 9
            index += 1  # A long or double takes two entries.
        else:
            raise ValueError(f"unknown constant {tag}")
        index += 1
    for entry in list(pool.values()):
        if not isinstance(entry, tuple):
            continue
        if entry[0] == 7:
            owner, member = pool[entry[1]], None
        elif entry[0] in (9, 10, 11):
            owner = pool[pool[entry[1]][1]]
            _, name, descriptor = pool[entry[2]]
            member = pool[name] if entry[0] == 9 else pool[name] + pool[descriptor]
        else:
            continue
        if owner.startswith(PLATFORM) and not owner.startswith(REWRITTEN):
            yield owner, member


def problems(api, min_sdk, folders):
    for folder in folders:
        for path in sorted(Path(folder).rglob("*.class")):
            for owner, member in sorted(set(references(path.read_bytes())), key=str):
                since = api.since(owner, member)
                if since is None or since > min_sdk:
                    level = "not on Android" if since is None else f"API {since}"
                    yield f"{path.relative_to(folder)}: {owner}{'.' + member if member else ''} ({level})"


def api_versions():
    """The newest installed platform's list."""
    sdk = os.environ.get("ANDROID_HOME")
    if not sdk:
        properties = Path(__file__).resolve().parent.parent / "local.properties"
        lines = properties.read_text().splitlines() if properties.exists() else []
        sdk = next((line.split("=", 1)[1].strip() for line in lines if line.startswith("sdk.dir=")), None)
    lists = Path(sdk or ".").glob("platforms/android-*/data/api-versions.xml")
    newest = max(lists, default=None, key=lambda path: [int(n) for n in re.findall(r"\d+", path.parts[-3])])
    if newest is None:
        raise SystemExit("No Android SDK platform found: set ANDROID_HOME.")
    return newest


def main(arguments):
    min_sdk, folders = int(arguments[0]), arguments[1:]
    found = list(problems(Api(api_versions()), min_sdk, folders))
    for line in found:
        print(line)
    if found:
        print(f"{len(found)} calls that minSdk {min_sdk} does not have.")
    return 1 if found else 0


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
