package opus

// The tables of libopus come from reference/opus (scripts/fetch-reference.sh).
//go:generate go run ../../../cmd/glutter-gen opustables -reference ../../../reference/opus -out .

// The reference of the concealment test is what libopus, built from reference/opus with the C compiler, decodes.
//go:generate go run ./internal/genplcref -reference ../../../reference/opus -vectors ../../../reference/opus_testvectors/opus_newvectors -out testdata
