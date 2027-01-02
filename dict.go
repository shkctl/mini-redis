package main

import (
	"math"
	"strconv"
)

const dict_hash_function_seed = 5381
const DICT_OK = 0
const DICT_ERR = 1
const DICT_HT_INITIAL_SIZE = 4 //字典数组空间初始化长度
const dict_force_resize_ratio = 5

var dict_can_resize = true

/*
*
字典元素回调处理函数结构定义:
1. privData 数组:索引0为存放元素的链表,索引1 额外的redis obj对象
2. de :当前要处理的键值对
*/
type dictScanFunction func(privData [2]any, de *dictEntry)

/**
 * 字典键值对定义
 */
type dictEntry struct {
	//存储key
	key *robj
	//存储value
	val *robj
	//存储后继节点
	next *dictEntry
}

/**
 * 字典哈希表定义
 */
type dictht struct {
	//存储键值对的数组
	table *[]*dictEntry
	//记录hash table的大小
	size     uint64
	sizemask int
	//记录数组存储了多少个键值对
	used uint64
}

/**
 * 字典核心数据结构定义
 */
type dict struct {
	dType    *dictType
	privdata *interface{}
	//存储键值对的两个数组
	ht        *[2]dictht
	rehashidx int64
	iterators int
}

/**
 * 字典类型特定函数定义
 */
type dictType struct {
	hashFunction  func(key string) int
	keyDup        func(privdata *interface{}, key *interface{}) *interface{}
	valDup        func(privdata *interface{}, obj *interface{}) *interface{}
	keyCompare    func(privdata *interface{}, key1 string, key2 string) bool
	keyDestructor func(privdata *interface{}, key *interface{})
	valDestructor func(privdata *interface{}, obj *interface{})
}

/* ============================ 字典顺序迭代器 ============================
 * 对应 Redis 的 dictGetIterator / dictNext / dictReleaseIterator。
 * 跨越 ht[0] 与 ht[1] 两张表(渐进式 rehash 时元素分布其中)。
 *
 * 安全前提:迭代一个 dict 期间不能修改该 dict(否则 rehash 搬动 bucket 会
 * 导致漏扫/重复)。本项目集合运算只读迭代源集合、写入独立的 result dict,
 * 满足此前提,故无需 Redis 的 safe/fingerprint 引用计数机制。
 */
type dictIterator struct {
	d     *dict
	table int        // 当前所在表:0 或 1
	index int64      // 当前 bucket 下标,首次调用前为 -1
	entry *dictEntry // 当前正在返回的 entry
	next  *dictEntry // entry 的后继(预先保存,避免迭代中被改链)
}

func dictCreate(typePtr *dictType, privDataPtr *interface{}) *dict {
	//初始化字典及其ht数组空间
	d := dict{ht: &[2]dictht{}}
	_dictInit(&d, privDataPtr, typePtr)
	return &d
}

func _dictInit(d *dict, privDataPtr *interface{},
	typePtr *dictType) int {
	//重置哈希表空间
	_dictReset(&(d.ht)[0])
	_dictReset(&(d.ht)[1])

	d.privdata = privDataPtr
	d.dType = typePtr
	//设置rehashidx为-1,代表当前不存在渐进式哈希
	d.rehashidx = -1
	//设置iterators为0,代表字典并不存在迭代
	d.iterators = 0

	return DICT_OK

}

func _dictReset(ht *dictht) {
	ht.table = nil
	ht.size = 0
	ht.sizemask = 0
	ht.used = 0
}

func _dictExpandIfNeeded(d *dict) int {
	if dictIsRehashing(d) {
		return DICT_OK
	}

	if d.ht[0].size == 0 {
		dictExpand(d, DICT_HT_INITIAL_SIZE)
	}

	if d.ht[0].used >= d.ht[0].size &&
		(dict_can_resize || d.ht[0].used/d.ht[0].size > dict_force_resize_ratio) {
		dictExpand(d, d.ht[0].size<<1)
	}
	return DICT_OK
}

func dictAdd(d *dict, k *robj, v *robj) int {
	//将key存储到哈希表某个索引中,如果成功则返回这个key对应的entry的指针
	entry := dictAddRaw(d, k)
	if entry == nil {
		return DICT_ERR
	}
	//将entry的val设置为v
	entry.val = v
	return DICT_OK
}

func dictAddRaw(d *dict, k *robj) *dictEntry {
	//如果正处于渐进式哈希则会驱逐一部分元素到数组1中
	if dictIsRehashing(d) {
		_dictRehashStep(d)
	}
	//检查索引是否正确，若为-1则说明异常直接返回nil
	index := _dictKeyIndex(d, k)
	//检查key是否存在
	if index == -1 {
		return nil

	}
	//根据渐进式哈希表确定table
	var ht *dictht
	if dictIsRehashing(d) {
		ht = &d.ht[1]
	} else {
		ht = &d.ht[0]
	}

	//通过头插法将元素插入到数组中
	entry := &dictEntry{key: k}
	entry.next = (*(ht.table))[index]
	(*(ht.table))[index] = entry
	//累加used告知数组增加一个元素
	ht.used++

	return entry
}

func dictDelete(ht *dict, key *robj) int {
	return dictGenericDelete(ht, key, 0)
}

// 删除字典中的key
func dictGenericDelete(d *dict, k *robj, nofree int) int {
	//若size为0则说明没有bucket还未初始化,直接返回错误
	if d.ht[0].size == 0 {
		return DICT_ERR
	}

	if dictIsRehashing(d) {
		_dictRehashStep(d)
	}
	//哈希定位bucket
	var h int
	var key string
	isNum := false
	if isObjectRepresentableAsLongLong(k, nil) == C_OK {
		n := (*k.ptr).(int64)
		str := strconv.FormatInt(n, 10)
		h = dictGenHashFunction(str, len(str))
		key = str

		isNum = true
	} else {
		key = (*k.ptr).(string)
		h = dictGenHashFunction(key, len(key))
	}

	for i := 0; i < 2; i++ {
		var preDe *dictEntry
		idx := h & d.ht[i].sizemask
		he := (*(d.ht[i].table))[idx]
		//遍历链表直到找到这个key
		for he != nil {

			isKeyEquals := false

			if isNum {
				isKeyEquals = strconv.FormatInt((*he.key.ptr).(int64), 10) == key
			} else {
				isKeyEquals = (*he.key.ptr).(string) == key
			}
			if isKeyEquals {
				//如果preDe非空则说明被删除元素he在中间,则将he前驱指向he后继
				if preDe != nil {
					preDe.next = he.next
				} else { //否则说明被删除元素he是数组的第一个元素,则直接让数组的第一个元素为he的后继节点
					(*(d.ht[i].table))[idx] = he.next
				}
				//减少used告知数组减少一个元素
				d.ht[i].used--
				if nofree != 0 {
					//help gc
					he = nil
				}
				return DICT_OK
			}
			preDe = he
			he = he.next
		}

		if !dictIsRehashing(d) {
			break
		}
	}

	return DICT_ERR
}

// 原有go map字典操作更新函数,已废弃
func dictReplace_new(d map[string]*robj, key *robj, val *robj) bool {
	k := (*key.ptr).(string)
	if _, e := d[k]; e {
		d[k] = val
		return false
	} else {
		d[k] = val
		return true
	}

}

func dictReplace(d *dict, key *robj, val *robj) bool {
	//先尝试用dictadd添加键值对,若成功则说明这个key不存在,完成后直接返回
	if dictAdd(d, key, val) == DICT_OK {
		return true
	}
	//否则通过dictFind定位到entry,修改值再返回true
	de := dictFind(d, (*key.ptr).(string))
	if de == nil {
		return false
	}
	de.val = val
	return true

}

func dictFind(d *dict, key string) *dictEntry {
	//查看哈希表数组是否都为空,若都为空则直接返回
	if d.ht[0].used+d.ht[1].used == 0 {
		return nil
	}
	//若元素正处于渐进式哈希则进行一次元素驱逐
	if dictIsRehashing(d) {
		_dictRehashStep(d)
	}
	//定位查询key对应的哈希值
	h := dictGenHashFunction(key, len(key))
	//执行最多两次的遍历(因为我们有两个哈希表,一个未扩容前使用,一个出发扩容后作为渐进式哈希的驱逐点)
	for i := 0; i < 2; i++ {
		//基于位运算定位索引
		idx := h & d.ht[i].sizemask
		//定位到对应bucket桶,通过遍历定位到本次要检索的key
		he := (*d.ht[i].table)[idx]
		for he != nil {
			if (*he.key.ptr).(string) == key {
				return he
			}
			he = he.next
		}
		//若未进行渐进式哈希则说明哈希表-1没有元素,直接结束循环,反之执行2次遍历
		if !dictIsRehashing(d) {
			break
		}
	}

	return nil

}

func dictIsRehashing(d *dict) bool {
	return d.rehashidx != -1
}

func _dictKeyIndex(d *dict, key *robj) int {

	var idx int
	if _dictExpandIfNeeded(d) == DICT_ERR {
		return -1
	}

	//计算索引位置
	var h int
	if isObjectRepresentableAsLongLong(key, nil) == C_OK {
		str := strconv.FormatInt((*key.ptr).(int64), 10)
		h = d.dType.hashFunction(str)
	} else {
		h = d.dType.hashFunction((*key.ptr).(string))
	}

	//基于索引定位key
	for i := 0; i < 2; i++ {
		//通过位运算计算数组存储的索引
		idx = h & d.ht[i].sizemask
		he := (*(d.ht[i].table))[idx]
		//判断这个索引下是否存在相同的key,如果存在则返回-1,告知外部不用添加entry,有需要直接改dictentry的val即可
		for he != nil {
			if d.dType.keyCompare(nil, (*key.ptr).(string), (*he.key.ptr).(string)) {
				return -1
			}
			he = he.next
		}

		// 如果正在rehash，则检查ht[1]
		if !dictIsRehashing(d) {
			break
		}
	}

	return idx
}

func _dictRehashStep(d *dict) {
	if d.iterators == 0 {
		dictRehash(d, 1)
	}
}

// 渐进式哈希
func dictRehash(d *dict, n int) int {
	//最大容错次数
	empty_visits := n * 10

	if !dictIsRehashing(d) {
		return 0
	}
	//循环n次的渐进式重试，在最大限制内完成
	for n > 0 && d.ht[0].used != 0 {
		n--
		var de *dictEntry
		var nextde *dictEntry
		//定位到非空的bucket桶
		for (*(d.ht[0].table))[d.rehashidx] == nil {
			d.rehashidx++
			empty_visits--
			//一旦访问空bucket超过10次则返回
			if empty_visits == 0 {
				return 1
			}
		}
		//从非空的bucket桶开始
		de = (*(d.ht[0].table))[d.rehashidx]

		for de != nil {
			//再哈希定位元素通过头插法迁移元素到ht[1]
			nextde = de.next
			h := dictGenHashFunction((*de.key.ptr).(string), len((*de.key.ptr).(string))) & d.ht[1].sizemask
			de.next = (*(d.ht[1].table))[h]
			(*(d.ht[1].table))[h] = de

			d.ht[0].used--
			d.ht[1].used++

			de = nextde
		}
		//rehashidx+1告知下一次驱逐的索引位置
		(*(d.ht[0].table))[d.rehashidx] = nil
		d.rehashidx++
	}
	//ht[0]为空则原子交换,将ht[1]变为ht[0]
	if d.ht[0].used == 0 {
		d.ht[0].table = nil
		d.ht[0] = d.ht[1]
		_dictReset(&(d.ht[1]))
		d.rehashidx = -1
	}

	return 1

}

// 字典扩容或缩容
func dictExpand(d *dict, size uint64) int {
	var n dictht
	//基于插入size计算大于等于当前size的2的次幂
	realSize := _dictNextPower(size)
	//健壮性校验
	if dictIsRehashing(d) || d.ht[0].used > size {
		return DICT_ERR
	}

	if realSize == d.ht[0].size {
		return DICT_ERR
	}
	//基于最新元素大小创建数组n
	n.size = realSize
	n.sizemask = int(realSize - 1)
	n.table = &[]*dictEntry{}
	table := make([]*dictEntry, realSize)
	n.table = &table

	n.used = 0

	if d.ht[0].table == nil {
		d.ht[0] = n
		return DICT_OK
	}
	//数组1指向数组n
	d.ht[1] = n
	/**
	再哈希索引设置为0覆盖默认值-1,
	告知后续操作当前需要再哈希迁移,
	且从索引0开始迁移
	*/
	d.rehashidx = 0

	return DICT_OK

}

func _dictNextPower(size uint64) uint64 {
	i := DICT_HT_INITIAL_SIZE
	//超出上限则取上限
	if size >= math.MaxInt64 {
		return math.MaxInt64 + 1
	}
	//从初始化长度开始,通过<<1 即不断乘2 获取足够容纳元素的size
	for true {
		if uint64(i) >= size {
			break
		}
		i = i << 1
	}
	return uint64(i)
}

func dictGetKey(he *dictEntry) *robj {
	return he.key
}

func dictGetVal(he *dictEntry) *robj {
	return he.val
}

/*
*
返回当前字典的槽位总数,即底层实现两个的数组容量之和
*/
func dictSlots(d *dict) uint64 {
	return d.ht[0].size + d.ht[1].size
}

func dictSize(d *dict) uint64 {
	return d.ht[0].used + d.ht[1].used
}

/*
*
判断当前使用的数组是否需要缩容
*/
func htNeedsResize(d *dict) bool {
	//获取字典底层数组的长度总和
	size := dictSlots(d)
	//获取各个数组中元素的总和
	used := dictSize(d)
	/**
	满足以下两个条件即判定可缩容
	1.数组空间大于10(至少扩容过1次)
	2. 空间使用率小于 10%
	*/
	return size > DICT_HT_INITIAL_SIZE &&
		((used * 100 / size) < HASHTABLE_MIN_FILL)

}

func dictResize(d *dict) int {
	// 禁止调整容量或正在执行渐进式再哈希时，暂缓本次缩容
	if !dict_can_resize || dictIsRehashing(d) {
		return DICT_ERR
	}
	//获取数组0,即当前
	minimal := d.ht[0].used
	//缩容后的数组空间至少为4 ,即二进制100
	if minimal < DICT_HT_INITIAL_SIZE {
		minimal = DICT_HT_INITIAL_SIZE
	}
	//执行expand获取缩容后的数组,并设置到ht[1]
	return dictExpand(d, minimal)
}

func dictGetIterator(d *dict) *dictIterator {
	return &dictIterator{d: d, table: 0, index: -1}
}

func dictReleaseIterator(it *dictIterator) {}

// dictNext 返回下一个 entry;遍历完毕返回 nil。
func dictNext(it *dictIterator) *dictEntry {
	for {
		// 先沿当前桶链表前进
		if it.entry != nil {
			it.entry = it.next
			if it.entry != nil {
				it.next = it.entry.next
				return it.entry
			}
		}
		// 链表走完,在当前表里找下一个非空 bucket
		for {
			ht := &it.d.ht[it.table]
			it.index++
			if uint64(it.index) < ht.size && ht.table != nil {
				e := (*ht.table)[it.index]
				if e != nil {
					it.entry = e
					it.next = e.next
					return e
				}
				continue // 空 bucket,继续扫
			}
			// 当前表已扫尽:若正在 rehash 且 ht[0] 刚扫完,转到 ht[1]
			if dictIsRehashing(it.d) && it.table == 0 {
				it.table = 1
				it.index = -1
				continue
			}
			return nil
		}
	}
}

// 反转二进制位
func rev(v uint64) uint64 {
	//获取待翻转的数的二进制位
	s := uint64(64) // 8 * sizeof(uint64)
	//获得一个全1的掩码,注意:^运算 在go语言中为取反运算
	mask := ^uint64(0)
	//二进制位除2,步入下面的循环进行二分翻转,例如二进制0000 1111,对应除2的位为4,第一轮翻转结果为1111 0000
	s >>= 1
	for s > 0 {
		//获得低位全1的掩码,例如1111 1111 经过移位+异或运算获得0000 1111
		mask ^= (mask << s)
		/**
		 进行高低位翻转,假设传入v:0000 1111,对应位数为8,s位2,对应执行步骤为:
		(v >> s) & mask => (0000 1111>>4) & 0000 1111=> 0000 0000 & 0000 1111 => 0000 0000
		 (v << s) & ^mask => (0000 1111<<4) & 1111 0000=> 1111 0000 & 1111 0000 => 1111 0000
		最终两个抑或运算,获得 1111 0000 完成4位翻转

		*/
		v = ((v >> s) & mask) | ((v << s) & ^mask)
		s >>= 1
	}
	return v
}

/**
 * 扫描字典元素并存入字典
 * @param d 字典
 * @param v 扫描起始位置
 * @param fn 回调函数 本次传入的是scanCallback
 * @param privData 回调函数的参数,我们只需要知道数组0为链表即可
 */
func dictScan(d *dict,
	v int64,
	fn dictScanFunction,
	privData [2]any) int64 {

	var t0, t1 *dictht
	var de *dictEntry
	var m0, m1 int64
	//若字典为空直接返回
	if dictSize(d) == 0 {
		return 0
	}
	//非渐进式哈希,直接扫描数组0
	if !dictIsRehashing(d) {
		t0 = &(d.ht[0])
		m0 = int64(t0.sizemask)
		//定位具体bucket
		de = (*t0.table)[v&m0]
		//若bucket非空,通过回调函数fn将元素值存入链表中
		for de != nil {
			fn(privData, de)
			de = de.next
		}
		/**
		完成反向递增,例如 数组为4 对应mask则是低2位, 该算法就是不断通过低2位向右+1, 对应0000 的迭代则是:
		0000 0010 0001 0011 =>0 2 1 3
		*/
		v |= ^m0
		v = int64(rev(uint64(v)))
		v++
		v = int64(rev(uint64(v)))
	} else {
		//渐进式哈希场景:ht[0] 与 ht[1] 同时存在,需要把两张表都扫到
		t0 = &(d.ht[0])
		t1 = &(d.ht[1])

		//算法前置条件:t0 必须是小表、t1 必须是大表,保证扫描走到for循环的反向递增扫荡逻辑避免漏扫
		if t0.size > t1.size {
			t0 = &(d.ht[1])
			t1 = &(d.ht[0])
		}

		m0 = int64(t0.sizemask)
		m1 = int64(t1.sizemask)

		//小表只扫 v 对应的那 1 个 bucket
		de = (*t0.table)[v&m0]
		for de != nil {
			fn(privData, de)
			de = de.next
		}

		//大表扫描所有"低位与 v&m0 一致"的若干 bucket
		for {
			de = (*t1.table)[v&m1]
			for de != nil {
				fn(privData, de)
				de = de.next
			}

			//在大表 mask 空间里做一次反向二进制 +1
			v |= ^m1
			v = int64(rev(uint64(v)))
			v++
			v = int64(rev(uint64(v)))

			//差异位 m0^m1 全部归 0 时,v 已推进到下一个小表 bucket,可退出
			if v&(m0^m1) == 0 {
				break
			}
		}
	}

	return v
}

func dictEnableResize() {
	dict_can_resize = true
}

func dictDisableResize() {
	dict_can_resize = false
}
