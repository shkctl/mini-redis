package main

/*Error codes */

const C_OK = 0
const C_ERR = -1
const HASHTABLE_MIN_FILL = 10     /* Minimal hash table fill 10% */
const OBJ_ENCODING_RAW = 0        /* Raw representation */
const OBJ_ENCODING_INT = 1        /* Encoded as integer */
const OBJ_ENCODING_HT = 2         /* Encoded as hash table */
const OBJ_ENCODING_ZIPMAP = 3     /* Encoded as zipmap */
const OBJ_ENCODING_LINKEDLIST = 4 /* Encoded as regular linked list */
const OBJ_ENCODING_ZIPLIST = 5    /* Encoded as ziplist */
const OBJ_ENCODING_INTSET = 6     /* Encoded as intset */
const OBJ_ENCODING_SKIPLIST = 7   /* Encoded as skiplist */
const OBJ_ENCODING_EMBSTR = 8     /* Embedded sds string encoding */
const OBJ_ENCODING_QUICKLIST = 9  /* Encoded as linked list of ziplists */

/* Object types */
const OBJ_STRING = 0
const OBJ_LIST = 1
const OBJ_SET = 2
const OBJ_ZSET = 3
const OBJ_HASH = 4

var dbDictType = dictType{
	hashFunction:  dictSdsHash,
	keyDup:        nil,
	valDup:        nil,
	keyCompare:    dictEncObjKeyCompare,
	keyDestructor: nil,
	valDestructor: nil,
}

/* Sets type hash table */
var setDictType = dictType{
	hashFunction:  dictSdsHash,
	keyDup:        nil,
	valDup:        nil,
	keyCompare:    dictEncObjKeyCompare,
	keyDestructor: nil,
	valDestructor: nil,
}

func dictSdsHash(key string) int {
	return dictGenHashFunction(key, len(key))
}

func dictGenHashFunction(key string, kLen int) int {
	const m uint32 = 0x5bd1e995
	const r uint32 = 24

	// MurmurHash2：按字节读取，每轮处理 4 个字节
	data := key
	h := uint32(dict_hash_function_seed) ^ uint32(kLen)

	pos := 0
	for kLen >= 4 {
		k := uint32(data[pos]) | uint32(data[pos+1])<<8 |
			uint32(data[pos+2])<<16 | uint32(data[pos+3])<<24
		k *= m
		k ^= k >> r
		k *= m
		h *= m
		h ^= k

		pos += 4
		kLen -= 4
	}

	// 处理尾部不足 4 字节的部分
	switch kLen {
	case 3:
		h ^= uint32(data[pos+2]) << 16
		fallthrough
	case 2:
		h ^= uint32(data[pos+1]) << 8
		fallthrough
	case 1:
		h ^= uint32(data[pos])
		h *= m
	}

	h ^= h >> 13
	h *= m
	h ^= h >> 15
	return int(h)

}

func dictEncObjKeyCompare(privdata *interface{}, key1 string, key2 string) bool {
	return key1 == key2
}

func scardCommand(c *redisClient) {
	o := lookupKeyReadOrReply(c, c.argv[1], shared.czero)

	if o == nil || checkType(c, o, OBJ_SET) {
		return
	}

	addReplyLongLong(c, int64(setTypeSize(o)))
}

func saddCommand(c *redisClient) {

	added := 0

	set := lookupKeyWrite(c.db, c.argv[1])

	if set == nil {
		set = setTypeCreate(c.argv[2])
		dbAdd(c.db, c.argv[1], set)
	} else if set.robjType != OBJ_SET {

		addReply(c, shared.wrongtypeerr)
		return

	}

	for i := 2; i < int(c.argc); i++ {
		if setTypeAdd(set, tryObjectEncoding(c.argv[i])) {
			added++
		}

	}

	addReplyLongLong(c, int64(added))

}

// setTypeIsMember
func sismemberCommand(c *redisClient) {

	set := lookupKeyReadOrReply(c, c.argv[1], shared.czero)

	if set == nil || checkType(c, set, OBJ_SET) {
		return
	}

	if setTypeIsMember(set, c.argv[2]) {
		addReply(c, shared.cone)
	} else {
		addReply(c, shared.czero)
	}

}

func sremCommand(c *redisClient) {
	set := lookupKeyWriteOrReply(c, c.argv[1], shared.czero)
	if set == nil {
		return
	}

	if checkType(c, set, OBJ_SET) {
		return
	}

	deleted := 0
	for i := 2; i < int(c.argc); i++ {
		if setTypeRemove(set, tryObjectEncoding(c.argv[i])) {
			deleted++

			if setTypeSize(set) == 0 {
				dbDelete(c.db, c.argv[1])
				break
			}
		}
	}

	addReplyLongLong(c, int64(deleted))
}
