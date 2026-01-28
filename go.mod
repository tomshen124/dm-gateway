module dm-gateway

go 1.22

require dm v0.0.0-00010101000000-000000000000

require (
	github.com/golang/snappy v0.0.4 // indirect
	golang.org/x/text v0.14.0 // indirect
)

// Use the local dm driver directory
replace dm => ./dm
