# Contoh rule firewall SNMP + FTP backup Modul 11 (kontrak Bab 17.6.4).
# SNMP hanya untuk IP OLT yang terdaftar; FTP backup hanya dari container.

# SNMP ke OLT (ganti 10.20.30.40 dengan IP OLT nyata):
/ip firewall filter add chain=forward action=accept protocol=udp dst-address=10.20.30.40 dst-port=161 \
    src-address=172.18.0.2/32 comment="Billas SNMP OLT (hanya container)" place-before=0

# FTP backup RouterOS (hanya saat FEATURE_ROUTER_BACKUP=true):
/ip firewall filter add chain=input action=accept protocol=tcp dst-port=21 \
    src-address=172.18.0.2/32 comment="Billas FTP backup (hanya container)" place-before=0

# Data pasif FTP kembali lewat established,related (kontrak §17.6.4):
/ip firewall filter add chain=forward action=accept connection-state=established,related comment="FTP data pasif"
