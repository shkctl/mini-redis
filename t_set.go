package main

import (
	"log"
	"strconv"
)

func setTypeCreate(value *robj) *robj {
	if isObjectRepresentableAsLongLong(value, nil) == C_OK {
		return createIntsetObject()
	}
	return createSetObject()
}

func setTypeSize(subject *robj) uint64 {

	if subject.encoding == OBJ_ENCODING_HT {
		d := (*subject.ptr).(*dict)
		return dictSize(d)
	} else if subject.encoding == OBJ_ENCODING_INTSET {
		is := (*subject.ptr).(*intset)
		return uint64(intsetLen(is))
	}

	log.Panic("Unknown set encoding")
	return uint64(0)
}

func setTypeConvert(o *robj, enc int) {
	if enc != OBJ_ENCODING_HT {
		log.Panic("Unsupported set conversion")
		return
	}
	ptr := interface{}(o)
	d := dictCreate(&setDictType, &ptr)
	is := (*o.ptr).(*intset)

	intsetLength := intsetLen(is)
	dictExpand(d, uint64(intsetLength))

	for i := 0; i < intsetLength; i++ {
		num := _intsetGetEncoded(is, i, is.encoding)
		dictAdd(d, createStringObjectFromLongLong(num), nil)
	}

	o.encoding = OBJ_ENCODING_HT
	i := interface{}(d)
	o.ptr = &i
}

func setTypeAdd(subobject *robj, value *robj) bool {

	if subobject.encoding == OBJ_ENCODING_HT {
		d := (*subobject.ptr).(*dict)
		if dictAdd(d, value, nil) == DICT_OK {
			return true
		}
	} else if subobject.encoding == OBJ_ENCODING_INTSET {
		var llval int64

		if isObjectRepresentableAsLongLong(value, &llval) == C_OK {

			success := false
			is := (*subobject.ptr).(*intset)
			intsetAdd(is, llval, &success)

			if success {
				if intsetLen(is) > server.set_max_intset_entries {
					setTypeConvert(subobject, OBJ_ENCODING_HT)
				}
			}

			return true
		} else {
			setTypeConvert(subobject, OBJ_ENCODING_HT)
			d := (*subobject.ptr).(*dict)
			dictAdd(d, value, nil)
			return true
		}
	} else {
		log.Panic("Unknown set encoding")
	}

	return false
}

func setTypeIsMember(o *robj, value *robj) bool {

	if o.encoding == OBJ_ENCODING_HT {
		d := (*o.ptr).(*dict)
		k := (*value.ptr).(string)
		return dictFind(d, k) != nil
	} else if o.encoding == OBJ_ENCODING_INTSET {
		is := (*o.ptr).(*intset)
		s := (*value.ptr).(string)

		number, _ := strconv.ParseInt(s, 10, 64)

		return intsetFind(is, number)

	}

	log.Panic("Unknown set encoding")
	return false

}

func setTypeRemove(o *robj, value *robj) bool {
	if o.encoding == OBJ_ENCODING_HT {
		d := (*o.ptr).(*dict)
		if dictDelete(d, value) == DICT_OK {
			if htNeedsResize(d) {
				dictResize(d)
			}

			return true
		}
	} else if o.encoding == OBJ_ENCODING_INTSET {
		var llval int64
		if isObjectRepresentableAsLongLong(value, &llval) == C_OK {
			is := (*o.ptr).(*intset)
			success := false
			intsetRemove(is, llval, &success)

			return success
		}
	} else {
		log.Panic("Unknown set encoding")
	}

	return false
}
