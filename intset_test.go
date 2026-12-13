package main

import (
	"log"
	"math"
	"testing"
)

func TestIntset(t *testing.T) {
	is := intsetNew()
	//测试初始化指针是否正常
	if is == nil {
		log.Fatal("intset is empty")
	}
	//测试长度初始化是否正确
	if intsetLen(is) != 0 {
		log.Fatal("intset must be zero")
	}
	//测试编码类型初始值是否正确
	if is.encoding != INTSET_ENC_INT16 {
		log.Fatal("intset encoding must be int16")
	}

	is = intsetAdd(is, 0, nil)

	if intsetLen(is) != 1 {
		log.Fatal("intset add failed ")
	}
	//测试常规插入是否正常
	success := false
	is = intsetAdd(is, 1, &success)

	if success == false || intsetLen(is) != 2 {
		log.Fatal("intset add failed ")
	}

	intsetAdd(is, 3, nil)

	intsetAdd(is, 2, nil)

	if intsetLen(is) != 4 ||
		_intsetGetEncoded(is, 0, is.encoding) != 0 ||
		_intsetGetEncoded(is, 1, is.encoding) != 1 ||
		_intsetGetEncoded(is, 2, is.encoding) != 2 ||
		_intsetGetEncoded(is, 3, is.encoding) != 3 {
		log.Fatal("intset add failed ")
	}
	//测试极小值的整数升级式插入是否正常
	is = intsetAdd(is, math.MinInt32, nil)

	if is.encoding != INTSET_ENC_INT32 ||
		intsetLen(is) != 5 {
		log.Fatal("intset add failed ")
	}
	//测试极大值的整数升级插入是否正常
	is = intsetAdd(is, math.MaxInt64, nil)

	if _intsetGetEncoded(is, intsetLen(is)-1, is.encoding) != math.MaxInt64 {
		log.Fatal("intset add failed ")
	}
	//测试有效删除和无效删除是否正常逻辑执行
	intsetRemove(is, int64(591), nil)
	intsetRemove(is, int64(0), nil)
	intsetRemove(is, int64(1), nil)
	intsetRemove(is, int64(2), nil)
	intsetRemove(is, int64(3), nil)

	if intsetLen(is) != 2 {
		log.Fatal("intset remove failed")
	}
	if intsetFind(is, math.MaxInt64) == false {
		log.Fatal("intset search failed")
	}

}
