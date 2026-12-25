# Contoh user monitoring read-only Modul 11 (kontrak Bab 17.6.3).
# Jangan pakai password produksi di file ini; ganti di terminal router.
# User nodara-read: hanya baca REST + API binary, tanpa policy write.
/user group add name=nodara-readonly policy=read,api,rest-api,!local,!write,!policy,!test

/user add name=nodara-read group=nodara-readonly password=GANTI-PASSWORD-KUAT address=172.18.0.0/16 comment="Billas Modul 11 read-only"

# Batasi service REST dan API hanya untuk IP container Billas:
/ip service set [find name=www-ssl] disabled=yes
/ip service set [find name=api] address=172.18.0.2/32
/ip service set [find name=api-ssl] address=172.18.0.2/32

# Verifikasi spike (Bab 20): user nodara-read wajib DITOLAK saat menulis:
# /ppp/secret/set dari user ini harus error "permission denied".
