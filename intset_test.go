package main

import (
	"log"
	"testing"
)

func TestIntsetNew(t *testing.T) {
	is := intsetNew()

	if is == nil {
		log.Fatal("intset is empty")
	}

	if intsetLen(is) != 0 {
		log.Fatal("intset must be zero")
	}

	if is.encoding != INTSET_ENC_INT16 {
		log.Fatal("intset encoding must be int16")
	}

	is = intsetAdd(is, 0, nil)

	if intsetLen(is) != 1 {
		log.Fatal("add failed ")
	}

}
