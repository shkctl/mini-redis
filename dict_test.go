package main

import (
	"fmt"
	"log"
	"strconv"
	"testing"
)

func TestDictCreate(t *testing.T) {
	d := dictCreate(&dbDictType, nil)

	ht := d.ht

	if ht[0].table != nil || ht[1].table != nil {
		log.Fatal("table is not nil")
	}
	if ht[0].size != 0 || ht[1].size != 0 {
		log.Fatal("size is not 0")
	}
	if ht[0].used != 0 || ht[1].used != 0 {
		log.Fatal("used is not 0")
	}
	if ht[0].sizemask != 0 || ht[1].sizemask != 0 {
		log.Fatal("sizemask is not 0")
	}

	if d.rehashidx != -1 {
		log.Fatal("rehashidx is not -1")
	}

	if d.iterators != 0 {
		log.Fatal("iterators is not 0")
	}

}

func TestDictAdd(t *testing.T) {
	d := dictCreate(&dbDictType, nil)
	k := "hello"
	v := "mini-redis"

	dictAdd(d, createStringObject(&k, len(k)), createStringObject(&v, len(v)))
	entry := dictFind(d, k)

	ptr := entry.key.ptr
	s := (*ptr).(string)
	if s != "hello" {
		log.Fatal("key is not hello")
	}

	k1 := "key-1"
	v1 := "value-1"
	dictAdd(d, createStringObject(&k1, len(k1)), createStringObject(&v1, len(v1)))
	entry1 := dictFind(d, k1)
	ptr1 := entry1.key.ptr
	s1 := (*ptr1).(string)
	if s1 != "key-1" {
		log.Fatal("key is not key-1")
	}

}

func TestSameBucketInsertion(t *testing.T) {
	d := dictCreate(&dbDictType, nil)
	bucketMap := createHashBucketMap()

	count := 0

	for _, v := range (*bucketMap)[0] {
		dictAdd(d, createStringObject(&v, len(v)), nil)
		count++
		if count > 4 {
			break
		}
	}

	ht := d.ht[0]

	entries := (*ht.table)[0]
	for entries != nil {
		fmt.Println((*entries.key.ptr).(string))
		entries = entries.next
	}
	k := "9"
	find := dictFind(d, k)
	if find == nil {
		log.Fatal("key is not find ")
	}
}

func createHashBucketMap() *map[int][]string {
	sizemask := 3
	m := make(map[int][]string)
	for i := 0; i < 100; i++ {
		idx := dictSdsHash(strconv.Itoa(i)) & sizemask
		m[idx] = append(m[idx], strconv.Itoa(i))
	}
	for key, values := range m {
		fmt.Printf("%d: %v\n", key, len(values))
	}
	return &m
}

func TestDictReplace(t *testing.T) {
	d := dictCreate(&dbDictType, nil)
	k := "hello"
	v := "mini-redis"
	dictAdd(d, createStringObject(&k, len(k)), createStringObject(&v, len(v)))

	k1 := "hello"
	v1 := "sharkchili"
	replace := dictReplace(d, createStringObject(&k1, len(k1)), createStringObject(&v1, len(v1)))

	if !replace {
		log.Fatal("replace fail")
	}

}

func TestDictDelete(t *testing.T) {

	d := dictCreate(&dbDictType, nil)
	bucketMap := createHashBucketMap()

	count := 0

	for _, v := range (*bucketMap)[0] {
		dictAdd(d, createStringObject(&v, len(v)), nil)
		count++
		if count == 3 {
			break
		}
	}

	ht := &d.ht[0]
	printEntry((*ht.table)[0])

	//17 12 9 都可以进行一次删除操作
	nine := "9"
	dictDelete(d, createStringObject(&nine, 1))
	printEntry((*ht.table)[0])

	if ht.used != 2 {
		log.Fatal("delete fail ")
	}
	none := "123123"
	if dictDelete(d, createStringObject(&none, 4)) != DICT_ERR {
		log.Fatal("delete fail ")
	}

}

func TestDictDeleteDuringShrink(t *testing.T) {
	d := dictCreate(&dbDictType, nil)
	if dictExpand(d, 128) != DICT_OK {
		t.Fatal("初始化旧表失败")
	}

	// 两个键在旧表中都映射到 42 号桶。缩容时 94 仍在旧表，221 插入新表的链表头。
	kept, removed := "94", "221"
	if dictAdd(d, createStringObject(&kept, len(kept)), nil) != DICT_OK {
		t.Fatal("插入旧表失败")
	}
	if dictResize(d) != DICT_OK {
		t.Fatal("启动缩容失败")
	}
	key := createStringObject(&removed, len(removed))
	if dictAdd(d, key, nil) != DICT_OK {
		t.Fatalf("缩容期间插入键 %s 失败", removed)
	}
	if dictDelete(d, key) != DICT_OK {
		t.Fatalf("缩容期间删除键 %s 失败", removed)
	}

	idx := dictSdsHash(removed) & d.ht[0].sizemask
	if !dictIsRehashing(d) || (*d.ht[0].table)[idx] == nil {
		t.Fatal("未覆盖旧桶非空、跨表删除新桶头节点的场景")
	}
	if dictFind(d, removed) != nil {
		t.Fatalf("删除成功后仍能查到键 %s", removed)
	}

	dictRehash(d, int(d.ht[0].size))
	if dictIsRehashing(d) {
		t.Fatal("缩容未完成")
	}
	if dictSize(d) != 1 || dictFind(d, kept) == nil || dictFind(d, removed) != nil {
		t.Fatalf("缩容完成后应只保留键 %s", kept)
	}
}

func printEntry(entries *dictEntry) {
	fmt.Println("printEntry")
	for entries != nil {
		fmt.Println((*entries.key.ptr).(string))
		entries = entries.next
	}
}

func TestDictRehash(t *testing.T) {
	d := dictCreate(&dbDictType, nil)
	bucketMap := createHashBucketMap()

	// 取同一桶里的若干 key 触发扩容/渐进式 rehash，并记录实际添加的 key
	var keys []string
	for _, v := range (*bucketMap)[0] {
		dictAdd(d, createStringObject(&v, len(v)), nil)
		keys = append(keys, v)
		if len(keys) == 4 {
			break
		}
	}

	k := "1000"
	dictAdd(d, createStringObject(&k, len(k)), nil)
	keys = append(keys, k)

	// 此时应处于渐进式 rehash 中，验证所有 key 仍可在两张表间查到
	if !dictIsRehashing(d) {
		t.Fatalf("expected dict to be rehashing, rehashidx=%d", d.rehashidx)
	}
	for _, key := range keys {
		if dictFind(d, key) == nil {
			t.Fatalf("rehash fail: key %q not found", key)
		}
	}
}

/*
*
测试动态缩容
*/
func TestDictReSize(t *testing.T) {
	d := dictCreate(&dbDictType, nil)

	for i := 0; i < 100; i++ {
		k := strconv.Itoa(i)
		dictAdd(d, createStringObject(&k, 1), nil)
	}

	size := dictSlots(d)
	used := dictSize(d)

	fmt.Printf("size: %d  used: %d\n", size, used)

	if htNeedsResize(d) == true {
		log.Fatal("resize logic error ")
	}
	//执行删除,所有剩余元素将被驱逐到 ht[0]中
	for i := 0; i < 90; i++ {
		k := strconv.Itoa(i)
		if dictDelete(d, createStringObject(&k, 1)) != DICT_OK {
			log.Fatal("dict key delete error")
		}
	}
	//判断是否准确触发缩容
	if htNeedsResize(d) == false ||
		d.ht[1].table != nil {
		log.Fatal("dict rehash step error")
	}
	// 执行缩容
	if dictResize(d) != DICT_OK {
		t.Fatal("启动缩容失败")
	}

	// 剩余10个元素，预期新表容量为16
	if got := d.ht[1].size; got != 16 {
		t.Fatalf("ht[1] 的桶数为 %d，期望 16", got)
	}

	// 推进渐进式再哈希，限制执行次数以防死循环
	for left := d.ht[0].size; left > 0 && dictIsRehashing(d); left-- {
		dictRehash(d, 1)
	}

	// 验证缩容完成后的字典状态
	if dictIsRehashing(d) || d.ht[0].size != 16 ||
		d.ht[0].used != 10 || d.ht[1].table != nil {
		t.Fatal("缩容后两张表的状态不符合预期")
	}

	// 验证删除的90个元素和保留的10个元素
	for i := 0; i < 100; i++ {
		found := dictFind(d, strconv.Itoa(i)) != nil
		if found != (i >= 90) {
			t.Fatalf("缩容后 key %d 的存在状态不符合预期", i)
		}
	}
}
