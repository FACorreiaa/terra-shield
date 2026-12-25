"""Tests for check_api_level.py. Run: python3 -m unittest discover -s tools -p 'test_*.py'"""

import struct
import sys
import tempfile
import unittest
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))

import check_api_level as api_level  # noqa: E402

API = """<api version="3">
  <class name="java/lang/Object" since="1"><method name="hashCode()I"/></class>
  <class name="java/time/LocalDate" since="26">
    <extends name="java/lang/Object"/>
    <method name="now()V"/>
    <method name="ofInstant()V" since="34"/>
  </class>
  <class name="java/util/HexFormat" since="34"/>
</api>"""


def class_file(*methods):
    """The constant pool of a class that calls each (owner, name, descriptor)."""
    pool = []

    def add(entry):
        pool.append(entry)
        return len(pool)

    def text(value):
        return add(b"\x01" + struct.pack(">H", len(value)) + value.encode())

    pool.append(b"\x05" + bytes(8))  # A long: two entries, so what follows it is found only if it counts twice.
    pool.append(b"")
    for owner, name, descriptor in methods:
        owner_at = add(b"\x07" + struct.pack(">H", text(owner)))
        name_at = add(b"\x0c" + struct.pack(">HH", text(name), text(descriptor)))
        add(b"\x0a" + struct.pack(">HH", owner_at, name_at))
    return b"\xca\xfe\xba\xbe" + bytes(4) + struct.pack(">H", len(pool) + 1) + b"".join(pool)


class CheckApiLevelTest(unittest.TestCase):
    def problems(self, *methods):
        with tempfile.TemporaryDirectory() as folder:
            (Path(folder) / "api.xml").write_text(API)
            (Path(folder) / "Caller.class").write_bytes(class_file(*methods))
            return list(api_level.problems(api_level.Api(Path(folder) / "api.xml"), 28, [folder]))

    def test_a_method_newer_than_min_sdk_is_named_with_its_level(self):
        found = self.problems(("java/time/LocalDate", "now", "()V"), ("java/time/LocalDate", "ofInstant", "()V"))
        self.assertEqual(["Caller.class: java/time/LocalDate.ofInstant()V (API 34)"], found)

    def test_an_inherited_method_counts_from_where_it_is_declared(self):
        self.assertEqual([], self.problems(("java/time/LocalDate", "hashCode", "()I")))

    def test_a_newer_class_and_one_android_lacks_are_both_found(self):
        self.assertIn("Caller.class: java/util/HexFormat (API 34)", self.problems(("java/util/HexFormat", "of", "()V")))
        self.assertIn("Caller.class: java/rmi/Naming (not on Android)", self.problems(("java/rmi/Naming", "x", "()V")))

    def test_what_the_compiler_calls_and_the_app_s_own_classes_are_left_alone(self):
        own = ("com/example/Thing", "ofInstant", "()V")
        self.assertEqual([], self.problems(("java/lang/invoke/StringConcatFactory", "make", "()V"), own))


if __name__ == "__main__":
    unittest.main()
