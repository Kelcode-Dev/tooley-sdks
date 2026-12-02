"""Check release artefacts and exercise an installed wheel, without network access."""
from email.parser import BytesParser
import os
import json
from pathlib import Path
import subprocess
import sys
import tarfile
import tempfile
import tomllib
import zipfile

PACKAGE = Path(__file__).resolve().parents[1]
DIST = Path(sys.argv[1]).resolve() if len(sys.argv) > 1 else PACKAGE / "dist"
metadata = tomllib.loads((PACKAGE / "pyproject.toml").read_text())["project"]
version = metadata["version"]
contract_version = json.loads((PACKAGE.parents[1] / "contracts/openapi.json").read_text())["info"]["version"]
base = f"kelcode_tooley-{version}"
wheel = DIST / f"{base}-py3-none-any.whl"
sdist = DIST / f"{base}.tar.gz"
package_files = {f"tooley/{p.name}" for p in (PACKAGE / "src/tooley").iterdir()
                 if p.is_file() and p.suffix == ".py"} | {"tooley/py.typed"}
info = f"{base}.dist-info/"
expected = package_files | {info + name for name in (
    "METADATA", "WHEEL", "RECORD", "top_level.txt", "licenses/LICENSE")}
with zipfile.ZipFile(wheel) as z:
    assert set(z.namelist()) == expected, "Unexpected wheel contents"
    meta = BytesParser().parsebytes(z.read(info + "METADATA"))
    assert meta["Name"] == metadata["name"] and meta["Version"] == version
    assert meta["Requires-Python"] == metadata["requires-python"]
    assert len(meta.get_all("Requires-Dist", [])) == 1
    for name in package_files:
        assert z.read(name) == (PACKAGE / "src" / name).read_bytes()
with tarfile.open(sdist) as archive:
    names = {m.name.removeprefix(base + "/") for m in archive.getmembers() if m.isfile()}
    expected_src = {"CHANGELOG.md", "LICENSE", "MANIFEST.in", "README.md", "pyproject.toml", "PKG-INFO", "setup.cfg"}
    expected_src |= {"src/" + name for name in package_files}
    expected_src |= {"src/kelcode_tooley.egg-info/" + name for name in (
        "PKG-INFO", "SOURCES.txt", "dependency_links.txt", "requires.txt", "top_level.txt")}
    assert names == expected_src, "Unexpected source distribution contents"

with tempfile.TemporaryDirectory() as directory:
    target = Path(directory) / "installed"
    subprocess.run([sys.executable, "-m", "pip", "install", "--no-index", "--no-deps",
                    "--target", str(target), str(wheel)], check=True, cwd=directory)
    env = {**os.environ, "PYTHONPATH": str(target)}
    subprocess.run([sys.executable, "-c", "import tooley, pathlib; "
                    "assert pathlib.Path(tooley.__file__).is_relative_to(pathlib.Path('installed').resolve()); "
                    f"assert tooley.API_CONTRACT_VERSION == {contract_version!r}"],
                   check=True, cwd=directory, env=env)
    subprocess.run([sys.executable, "-m", "unittest", "discover", "-s", str(PACKAGE / "tests"), "-v"],
                   check=True, cwd=directory, env=env)
print("Wheel and sdist allowlists, metadata and installed-wheel tests passed")
