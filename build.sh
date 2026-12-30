#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")"
: "${LLVM_MINGW:?Define LLVM_MINGW como ruta del toolchain llvm-mingw UCRT para Linux x64}"
ROOT="$PWD"; C="$LLVM_MINGW/bin"
mkdir -p build/src build/static build/zstatic desktop/payload
unzip -qo vendor/proxmark3-029c9b02d.zip -d build/src
for f in bzip2 lz4 zlib; do tar xf "vendor/$f.tar.gz" -C build/src; done
P="$ROOT/build/src/proxmark3-029c9b02d"; BZ="$ROOT/build/src/bzip2-1.0.8"; LZ="$ROOT/build/src/lz4-1.10.0/lib"; Z="$ROOT/build/src/zlib-1.3.1"; S="$ROOT/build/static"
patch -d "$P" -p1 < patches/windows.patch
for f in blocksort huffman crctable randtable compress decompress bzlib; do "$C/x86_64-w64-mingw32-clang" -O2 -c "$BZ/$f.c" -o "$S/$f.o"; done
"$C/llvm-ar" rcs "$S/libbz2.a" "$S"/{blocksort,huffman,crctable,randtable,compress,decompress,bzlib}.o
for f in lz4 lz4frame lz4hc xxhash; do "$C/x86_64-w64-mingw32-clang" -O2 -c "$LZ/$f.c" -o "$S/$f.o"; done
"$C/llvm-ar" rcs "$S/liblz4.a" "$S"/{lz4,lz4frame,lz4hc,xxhash}.o
for f in adler32 compress crc32 deflate gzclose gzlib gzread gzwrite infback inffast inflate inftrees trees uncompr zutil; do "$C/x86_64-w64-mingw32-clang" -O2 -c "$Z/$f.c" -o "build/zstatic/$f.o"; done
"$C/llvm-ar" rcs "$S/libz.a" build/zstatic/*.o
cmake -S "$P/client" -B build/native -G Ninja -DCMAKE_SYSTEM_NAME=Windows -DCMAKE_SYSTEM_PROCESSOR=x86_64 -DCMAKE_C_COMPILER="$C/x86_64-w64-mingw32-clang" -DCMAKE_CXX_COMPILER="$C/x86_64-w64-mingw32-clang++" -DCMAKE_RC_COMPILER="$C/x86_64-w64-mingw32-windres" -DCMAKE_BUILD_TYPE=Release -DCMAKE_EXE_LINKER_FLAGS="-static" -DSKIPREADLINE=1 -DSKIPLINENOISE=1 -DSKIPGD=1 -DSKIPQT=1 -DSKIPBT=1 -DSKIPPYTHON=1 -DSKIPJANSSONSYSTEM=1 -DSKIPWHEREAMISYSTEM=1 -DBZIP2_INCLUDE_DIR="$BZ" -DBZIP2_LIBRARY_RELEASE="$S/libbz2.a" -DLZ4_INCLUDE_DIRS="$LZ" -DLZ4_LIBRARIES="$S/liblz4.a" -DZLIB_INCLUDE_DIR="$Z" -DZLIB_LIBRARY_RELEASE="$S/libz.a"
cmake --build build/native -j "${JOBS:-6}"
"$C/llvm-strip" --strip-unneeded build/native/proxmark3.exe -o desktop/payload/proxmark3.exe
(cd "$P/client"; zip -qr "$ROOT/desktop/payload/resources.zip" dictionaries resources luascripts lualibs cmdscripts pyscripts)
(cd desktop; "$C/x86_64-w64-mingw32-windres" campo.rc -O coff -o campo_windows_amd64.syso; GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -buildvcs=false -trimpath -ldflags="-s -w -H=windowsgui" -o ../Campo_Windows.exe .)
