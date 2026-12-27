#!/bin/bash
# Üç tür WiFi yazıcı taklidi (CUPS'un IPP Everywhere örneği)
cd /tmp
y() { ippeveprinter -2 -s 10,10 -n localhost -p $1 -k -d /tmp/ip/$2 -f $3 "$4" > /tmp/ip/$2.log 2>&1 & }
y 8501 pdf application/pdf,image/jpeg,image/pwg-raster "PDF Yazici"
y 8502 pwg image/pwg-raster,image/jpeg "PWG Yazici"
y 8503 jpg image/jpeg "JPG Yazici"
sleep 2
