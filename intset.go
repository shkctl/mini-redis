package main

import (
	"math"
)

const (
	INTSET_ENC_INT16 = 2
	INTSET_ENC_INT32 = 4
	INTSET_ENC_INT64 = 8
)

type intset struct {
	encoding uint8 //编码类型
	length   int   //整数集合的长度
	contents any   //存放元素的容器
}

func _intsetValueEncoding(v int64) uint8 {
	if v < math.MinInt32 || v > math.MaxInt32 {
		return INTSET_ENC_INT64
	}

	if v < math.MinInt16 || v > math.MaxInt16 {
		return INTSET_ENC_INT32
	}

	return INTSET_ENC_INT16
}

func _intsetGetEncoded(is *intset, pos int, enc uint8) int64 {
	var v64 int64
	var v32 int32
	var v16 int16

	if enc == INTSET_ENC_INT64 {
		v64 = is.contents.([]int64)[pos]
		return v64
	} else if enc == INTSET_ENC_INT32 {
		v32 = is.contents.([]int32)[pos]
		return int64(v32)
	} else {
		v16 = is.contents.([]int16)[pos]
		return int64(v16)
	}
}

func _intsetSet(is *intset, pos int, value int64) {
	if is.encoding == INTSET_ENC_INT16 {
		if pos == is.length {
			is.contents = append(is.contents.([]int16), int16(value))
			return
		}
		is.contents.([]int16)[pos] = int16(value)
	} else if is.encoding == INTSET_ENC_INT32 {
		if pos == is.length {
			is.contents = append(is.contents.([]int32), int32(value))
			return
		}
		is.contents.([]int32)[pos] = int32(value)
	} else if is.encoding == INTSET_ENC_INT64 {
		if pos == is.length {
			is.contents = append(is.contents.([]int64), value)
			return
		}
		is.contents.([]int64)[pos] = value
	}
}

/*
*
初始化整数集合
*/
func intsetNew() *intset {
	//创建整数集合指针
	is := new(intset)
	//初始化长度为0
	is.length = 0
	//默认整数集合采用2字节整数类型
	is.encoding = INTSET_ENC_INT16
	//初始化数组
	is.contents = make([]int16, 0)
	//返回指针
	return is
}

// 返回整数集合的元素数
func intsetLen(is *intset) int {
	return is.length
}

func intsetSearch(is *intset, value int64, pos *int) bool {
	min := 0
	max := is.length - 1
	mid := -1

	var cur int64
	/**
		fail fast机制,如果没有任何元素,直接设置pos为0,告知外部可操作空间为0
	    并返回false说明查询元素不存在
	*/
	if is.length == 0 {
		*pos = 0
		return false
	}
	/**
	第2个fail fast机制,如果查询元素小于容器极小值,或者大于极大值,则返回0或者length-1
	并返回false告知外部元素不存在
	*/
	if value < _intsetGetEncoded(is, 0, is.encoding) {
		if pos != nil {
			*pos = 0
		}

		return false
	} else if value > _intsetGetEncoded(is, int(is.length-1), is.encoding) {
		if pos != nil {
			*pos = is.length
		}
		return false
	}
	//经典的二分查找
	for max >= min {
		mid = (min + max) >> 1

		cur = _intsetGetEncoded(is, mid, is.encoding)

		if cur > value {
			max = mid - 1
		} else if cur < value {
			min = mid + 1
		} else { //若找到元素且pos不为空设置索引位置并返回true
			if pos != nil {
				*pos = mid
			}
			return true
		}
	}
	//返回当前元素可插入位置min
	*pos = min
	return false
}

/*
*

	查看查询元素value是否存在
*/
func intsetFind(is *intset, value int64) bool {
	//fail fast机制:如果查询元素大于容器当前编码,直接返回false,告知找不到元素
	if _intsetValueEncoding(value) > is.encoding {
		return false
	}
	//通过search函数检索元素是否存在
	return intsetSearch(is, value, nil)
}

func intsetResize(is *intset, len int) *intset {
	i := new(intset)

	i.length = len
	i.encoding = is.encoding

	if is.encoding == INTSET_ENC_INT16 {
		i.contents = make([]int16, is.length+1)
	} else if is.encoding == INTSET_ENC_INT32 {
		i.contents = make([]int32, is.length+1)
	} else {
		i.contents = make([]int64, is.length+1)
	}
	return i
}

func intsetAdd(is *intset, value int64, success *bool) *intset {
	//查询待插入函数的编码类型
	enc := _intsetValueEncoding(value)
	var pos int

	if success == nil {
		success = new(bool)
		*success = true
	}
	//若编码类型大于当前数组集合,执行整数集合升级再插入
	if enc > is.encoding {
		return intsetUpgradeAndAdd(is, value)
	} else { //反之二分搜索查看元素是否存在,若不存在基于pos执行插入
		if intsetSearch(is, value, &pos) {
			*success = false
			return is
		}
	}
	//若果pos小于既有容器范围,将pos位置所有元素往后移动一格,将目标元素插入
	if pos < is.length {
		intsetMoveTail(is, pos, pos+1)
		_intsetSet(is, pos, value)
	} else { //若大于容器长度,说明是插入一个最大值,直接追加到整数集合后面
		_intsetSet(is, pos, value)
	}

	//更新处理结果指针和整数集合长度
	*success = true
	is.length = is.length + 1
	return is
}

/*
*

	执行整数升级并插入
*/
func intsetUpgradeAndAdd(is *intset, value int64) *intset {
	//记录当前编码类型
	curenc := is.encoding
	//记录最新编码类型
	newenc := _intsetValueEncoding(value)
	length := is.length
	newLength := length + 1

	/**
	若value小于0,说明插入的是极小值,则prepend设置为1,告知后续逻辑,所有元素向后移动1格
	反之说明是极大值,prepend设置为0,告知所有元素无需移动
	*/
	var prepend int
	if value < 0 {
		prepend = 1
	} else {
		prepend = 0
	}

	is.encoding = newenc
	//创建一个全新的整数集合空间
	newIntset := intsetResize(is, is.length+1)

	//通过倒叙遍历,基于prepend将就有容器元素复制到新容器中
	for length > 0 {
		length = length - 1
		_intsetSet(newIntset, length+prepend, _intsetGetEncoded(is, length, curenc))
	}
	//is指向新元素
	is = newIntset
	//插入目标元素
	if prepend == 1 {
		_intsetSet(is, 0, value)
	} else {
		_intsetSet(is, newLength-1, value)
	}
	//更新长度
	is.length = newLength
	return is
}

func intsetMoveTail(is *intset, from int, to int) {

	if is.encoding == INTSET_ENC_INT16 {
		arr := is.contents.([]int16)
		arr = append(arr, 0)
		copy(arr[to:], arr[from:])

		is.contents = arr

	} else if is.encoding == INTSET_ENC_INT32 {
		arr := is.contents.([]int32)
		arr = append(arr, 0)
		copy(arr[to:], arr[from:])

		is.contents = arr
	} else {
		arr := is.contents.([]int64)
		arr = append(arr, 0)
		copy(arr[to:], arr[from:])

		is.contents = arr
	}

}

func intsetRemove(is *intset, value int64, success *bool) *intset {
	enc := _intsetValueEncoding(value)

	if success == nil {
		success = new(bool)
		*success = true
	}
	//查看编码类型是否大于容器类型,若大于说明是无效删除,直接返回false
	if enc > is.encoding {
		*success = false
		return is
	}

	var pos int
	//基于二分搜索,定位pos,然后将pos+1及其之后的元素往前覆盖,起到删除效果
	if intsetSearch(is, value, &pos) {
		intsetMoveTail(is, pos+1, pos)
		is.length = is.length - 1
		*success = true
		return is
	}

	*success = false
	return is

}
