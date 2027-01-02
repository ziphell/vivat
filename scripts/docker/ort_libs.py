#!/usr/bin/env python3
"""Collect the ONNX Runtime native libraries for one vivat Docker embed
variant into an output directory.

  ort_libs.py cpu      <wheel-dir>  <out-dir>
  ort_libs.py openvino <wheel-dir>  <out-dir>
  ort_libs.py cuda     <site-dir>   <out-dir>

cpu reads the onnxruntime wheel; openvino reads an onnxruntime wheel plus the
onnxruntime-ep-openvino plugin wheel (plugin .so + bundled OpenVINO runtime and
CPU/GPU plugins); cuda reads a pip --target directory that has
onnxruntime-gpu[cuda,cudnn] installed. Files with
identical content are stored once and symlinked under their other names, and
the runtime entry points (libonnxruntime.so, libonnxruntime.so.1) are created.
"""
import hashlib
import os
import shutil
import sys
import zipfile

FLOAT_KEEP = ("libonnxruntime.so", "libonnxruntime_providers_openvino.so",
              "libonnxruntime_providers_shared.so", "libopenvino.so",
              "libopenvino_c.so", "libopenvino_onnx_frontend.so",
              "libopenvino_auto_plugin.so", "libopenvino_hetero_plugin.so",
              "libopenvino_intel_cpu_plugin.so", "libopenvino_intel_gpu_plugin.so",
              "libtbb.so")


def wanted_plugin_lib(base):
    """Files taken from the onnxruntime-ep-openvino plugin wheel."""
    if not ".so" in base:
        return False
    if base.startswith("libopenvino_intel_npu_plugin"):
        return False
    return base.startswith(("libonnxruntime_providers_openvino_plugin",
                            "libopenvino", "libhwloc", "libtbb"))


class Collector:
    def __init__(self, out):
        self.out = out
        os.makedirs(out, exist_ok=True)
        self.by_hash = {}

    def add_bytes(self, name, data):
        base = os.path.basename(name)
        dst = os.path.join(self.out, base)
        h = hashlib.sha256(data).hexdigest()
        if h in self.by_hash:
            if os.path.lexists(dst):
                os.remove(dst)
            os.symlink(self.by_hash[h], dst)
            return
        with open(dst, "wb") as f:
            f.write(data)
        self.by_hash[h] = base

    def add_file(self, path):
        with open(path, "rb") as f:
            self.add_bytes(os.path.basename(path), f.read())

    def link(self, alias, target):
        dst = os.path.join(self.out, alias)
        if os.path.lexists(dst):
            os.remove(dst)
        os.symlink(target, dst)


def from_wheels(mode, wheel_dir, out):
    """cpu: onnxruntime core lib from the onnxruntime wheel.
    openvino: onnxruntime core lib + the standalone OpenVINO plugin EP
    (onnxruntime-ep-openvino wheel: plugin .so + OpenVINO runtime/plugins)."""
    c = Collector(out)
    wheels = sorted(os.path.join(wheel_dir, w) for w in os.listdir(wheel_dir) if w.endswith(".whl"))
    if not wheels:
        sys.exit(f"no wheels in {wheel_dir}")
    for w in wheels:
        with zipfile.ZipFile(w) as z:
            for n in z.namelist():
                base = os.path.basename(n)
                if "/capi/" in n and base.startswith("libonnxruntime.so"):
                    c.add_bytes(base, z.read(n))
                    continue
                if mode == "openvino" and n.startswith("onnxruntime_ep_openvino/") and wanted_plugin_lib(base):
                    c.add_bytes(base, z.read(n))
    finalize(c, out)


def from_site(site_dir, out):
    c = Collector(out)
    capi = os.path.join(site_dir, "onnxruntime", "capi")
    if not os.path.isdir(capi):
        sys.exit(f"no onnxruntime/capi in {site_dir}")
    for n in sorted(os.listdir(capi)):
        p = os.path.join(capi, n)
        if not os.path.isfile(p) and not os.path.islink(p):
            continue
        base = n
        if base.startswith("libonnxruntime_providers_tensorrt"):
            continue
        if base.startswith(("libonnxruntime", "libonnxruntime_providers")):
            c.add_file(p)
    nv = os.path.join(site_dir, "nvidia")
    if os.path.isdir(nv):
        for pkg in sorted(os.listdir(nv)):
            libdir = os.path.join(nv, pkg, "lib")
            if not os.path.isdir(libdir):
                continue
            for n in sorted(os.listdir(libdir)):
                if ".so" in n:
                    p = os.path.join(libdir, n)
                    if os.path.isfile(p) or os.path.islink(p):
                        c.add_file(os.path.realpath(p))
    finalize(c, out)


def finalize(c, out):
    names = [n for n in os.listdir(out) if n.startswith("libonnxruntime.so.") and not os.path.islink(os.path.join(out, n))]
    if not names:
        sys.exit("libonnxruntime.so.* was not found in the collected files")
    real = sorted(names)[-1]
    c.link("libonnxruntime.so", real)
    c.link("libonnxruntime.so.1", real)
    # Identical-content files are already stored once with symlinks for their
    # other names (e.g. libopenvino.so / libopenvino.so.2541), so every SONAME
    # referenced by a NEEDED entry resolves without further aliases.


def main():
    if len(sys.argv) != 4 or sys.argv[1] not in ("cpu", "openvino", "cuda"):
        sys.exit("usage: ort_libs.py cpu|openvino|cuda <src> <out>")
    mode, src, out = sys.argv[1], sys.argv[2], sys.argv[3]
    if mode == "cuda":
        from_site(src, out)
    else:
        from_wheels(mode, src, out)


if __name__ == "__main__":
    main()
