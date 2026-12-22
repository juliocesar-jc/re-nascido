# Compilador Go local do projeto (Git Bash): nada é instalado no Windows. Uso: . ferramentas/go-env.sh
B="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -W)"
export GOROOT="$B/go-1.27.5/go" GOPATH="$B/gopath" GOCACHE="$B/gocache" GOTOOLCHAIN=local GOPROXY=off GOFLAGS="-mod=readonly -buildvcs=false"
export PATH="$(cygpath -u "$B")/go-1.27.5/go/bin:$PATH"
