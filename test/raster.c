#include <cups/raster.h>
#include <stdio.h>
#include <stdlib.h>
#include <fcntl.h>
int main(int c,char**v){int f=open(v[1],O_RDONLY);cups_raster_t*r=cupsRasterOpen(f,CUPS_RASTER_READ);cups_page_header2_t h;int n=0;
while(cupsRasterReadHeader2(r,&h)){n++;printf("sayfa %d %ux%u dpi %u bpp %u cs %u dup %d n %u ct %u ft %u %s\n",n,h.cupsWidth,h.cupsHeight,h.HWResolution[0],h.cupsBitsPerPixel,h.cupsColorSpace,h.Duplex,h.cupsInteger[0],h.cupsInteger[1],h.cupsInteger[2],h.cupsPageSizeName);
char o[200];sprintf(o,"%s-%d.pnm",v[2],n);FILE*w=fopen(o,"wb");fprintf(w,"P%d %u %u 255\n",h.cupsBitsPerPixel==8?5:6,h.cupsWidth,h.cupsHeight);unsigned char*b=malloc(h.cupsBytesPerLine);unsigned y;for(y=0;y<h.cupsHeight;y++){if(!cupsRasterReadPixels(r,b,h.cupsBytesPerLine)){printf("KISA %u\n",y);break;}fwrite(b,1,h.cupsBytesPerLine,w);}fclose(w);}
printf("toplam %d\n",n);}
