#include "TSOpenDDL.h"
#include <cstring>
#include <iostream>
#include <string>
#include <type_traits>
using namespace Terathon;

struct Node final : Structure {
    bool flag = false;
    int32 number = 0;
    Buffer payload;
    Node() : Structure('NODE') {}
    bool ValidateProperty(const DataDescription *, const String<>& name, DataType *type, void **out) override {
        if (name == "flag") { *type = kDataBool; *out = &flag; }
        else if (name == "number") { *type = kDataInt32; *out = &number; }
        else if (name == "payload") { *type = kDataBase64; *out = &payload; }
        else return false;
        return true;
    }
};

struct Description final : DataDescription {
    Structure *CreateStructure(const String<>& name) const override {
        return name == "Node" ? new Node : nullptr;
    }
};

void bytes(const unsigned char *p, size_t n) {
    const char *hex = "0123456789abcdef";
    for (size_t i = 0; i < n; ++i) std::cout << hex[p[i] >> 4] << hex[p[i] & 15];
}

template<class T> void dump(const Structure *s) {
    auto a = static_cast<const DataStructure<T> *>(s);
    std::cout << a->GetDataElementCount() << ':';
    for (int i = 0; i < a->GetDataElementCount(); ++i) {
        if (i) std::cout << ',';
        const auto& v = a->GetDataElement(i);
        using V = typename T::PrimType;
        if constexpr (std::is_integral_v<V>) std::cout << +v;
        else if constexpr (std::is_same_v<V, Buffer>) bytes(v.template GetPointer<unsigned char>(), v.GetBufferSize());
        else if constexpr (std::is_same_v<V, String<>>) bytes(reinterpret_cast<const unsigned char *>(static_cast<const char *>(v)), v.GetStringLength());
        else {
            std::conditional_t<sizeof(V)==2, uint16, std::conditional_t<sizeof(V)==4, uint32, uint64>> bits;
            static_assert(sizeof(bits) == sizeof(v));
            std::memcpy(&bits, &v, sizeof(v));
            std::cout << std::hex << bits << std::dec;
        }
    }
}

int main() {
    std::string line;
    while (std::getline(std::cin, line)) {
        Description d;
        if (d.ParseText(line.c_str()) != kDataOkay) { std::cout << "ERR\n"; continue; }
        const auto *s = d.GetRootStructure()->GetFirstSubnode();
        if (!s) return 2;
        switch (s->GetStructureType()) {
#define SHOW(K) case kData##K: dump<K##DataType>(s); break
            SHOW(Bool); SHOW(Int8); SHOW(Int16); SHOW(Int32); SHOW(Int64);
            SHOW(UInt8); SHOW(UInt16); SHOW(UInt32); SHOW(UInt64);
            SHOW(Half); SHOW(Float); SHOW(Double); SHOW(String); SHOW(Base64);
#undef SHOW
            case 'NODE': {
                auto n = static_cast<const Node *>(s);
                std::cout << n->flag << ',' << n->number << ',';
                bytes(n->payload.GetPointer<unsigned char>(), n->payload.GetBufferSize());
                break;
            }
            default: return 3;
        }
        std::cout << '\n';
    }
}
