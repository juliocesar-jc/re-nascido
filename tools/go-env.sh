# The project's own Go compiler (Git Bash): nothing is installed in Windows. Use: . tools/go-env.sh
B="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -W)"
export GOROOT="$B/go-1.27.5/go" GOPATH="$B/gopath" GOCACHE="$B/gocache" GOTOOLCHAIN=local GOPROXY=off GOFLAGS="-mod=vendor -buildvcs=false"
export PATH="$(cygpath -u "$B")/go-1.27.5/go/bin:$PATH"
