module github.com/negativeone-fan/SJTU-Link

go 1.27.5

require (
	github.com/wsm25/swan v0.2.0
	golang.org/x/crypto v0.61.0
	gvisor.dev/gvisor v0.0.0-20250503011706-39ed1f5ac29c
)

require (
	github.com/andybalholm/brotli v1.2.7 // indirect
	github.com/google/btree v1.1.2 // indirect
	github.com/klauspost/compress v1.20.2 // indirect
	github.com/metacubex/utls v1.8.7 // indirect
	golang.org/x/exp v0.0.0-20240904232852-e7e105dedf7e // indirect
	golang.org/x/sys v0.51.0 // indirect
	golang.org/x/time v0.7.0 // indirect
)

replace github.com/wsm25/swan => ./third_party/swan
