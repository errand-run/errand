package means

// clang on the Windows errand boots ( Hugo, 19/12: `Cpp( 23, compiler = "clang" )`, errand installs llvm-mingw ): clang, lld and libc++
// for MinGW-w64 ( UCRT ), unpacked into the image when it is made. A project that builds with clang on the other systems ( loom ) builds
// there the same way; Visual Studio's compiler stays the one of `Cpp( 23 )`.

const (
	llvmMingwRelease = "20261006"
	llvmMingwName    = "llvm-mingw-" + llvmMingwRelease + "-ucrt-x86_64"
	llvmMingwRoot    = `C:\errand\llvm-mingw`
)

// llvmMingwInstalled: the line of PowerShell that puts llvm-mingw in the image, when it is not there yet
const llvmMingwInstalled = `$d = '` + llvmMingwRoot + `'; if ( -not ( Test-Path "$d\` + llvmMingwName + `\bin\clang++.exe" ) ) { ` +
	`New-Item -ItemType Directory -Force $d | Out-Null; $ProgressPreference = 'SilentlyContinue'; ` +
	`Invoke-WebRequest 'https://github.com/mstorsjo/llvm-mingw/releases/download/` + llvmMingwRelease + `/` + llvmMingwName + `.zip' -OutFile "$d\llvm-mingw.zip"; ` +
	`tar -xf "$d\llvm-mingw.zip" -C $d; if ( $LASTEXITCODE ) { throw "tar: exit $LASTEXITCODE" }; Remove-Item "$d\llvm-mingw.zip" }`

// llvmMingwVars: what a run is told of it: its compilers, their family, its programs first on the PATH
func llvmMingwVars() map[string]any {
	bin := llvmMingwRoot + `\` + llvmMingwName + `\bin` // ( a Windows path, whatever this machine is )
	return map[string]any{"CC": bin + `\clang.exe`, "CXX": bin + `\clang++.exe`, "ERRAND_CXX_KIND": "clang", "PATH": bin + ";%PATH%"}
}
