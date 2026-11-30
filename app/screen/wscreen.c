// wscreen — экран Weahsync на читалке PocketBook: картинка на весь экран,
// строка с адресом и кнопка «Готово». Программа завершается, когда пользователь
// нажал кнопку (или любую клавишу); основная программа считает это концом приёма
// и сама закрывает экран сигналом, если приём закончился с телефона.
//
// Запуск: wscreen <папка с картинками screen-ru.png и screen-en.png> <строка адреса>
//
// Собирается для ARM компилятором zig cc и линкуется с libinkview.so читалки,
// см. tools/screen.sh. Ниже — объявления только тех функций InkView, которые
// здесь нужны (имена и значения взяты из открытого PocketBook SDK).

#include <stdio.h>
#include <stdlib.h>
#include <string.h>

typedef struct ibitmap_s {
    unsigned short width;
    unsigned short height;
    unsigned short depth;
    unsigned short scanline;
    unsigned char data[];
} ibitmap;
typedef struct ifont_s ifont;
typedef int (*iv_handler)(int type, int par1, int par2);

extern void InkViewMain(iv_handler h);
extern void CloseApp(void);
extern int ScreenWidth(void);
extern int ScreenHeight(void);
extern void ClearScreen(void);
extern void FillArea(int x, int y, int w, int h, int color);
extern void DrawRect(int x, int y, int w, int h, int color);
extern ibitmap *LoadPNG(const char *path, int dither);
extern void DrawBitmap(int x, int y, const ibitmap *b);
extern void StretchBitmap(int x, int y, int w, int h, const ibitmap *src, int flags);
extern char *iv_get_default_font(int fonttype);
extern ifont *OpenFont(const char *name, int size, int aa);
extern void SetFont(const ifont *font, int color);
extern char *DrawTextRect(int x, int y, int w, int h, const char *s, int flags);
extern void FullUpdate(void);
extern void SetPanelType(int type);
extern const char *currentLang(void);

#define EVT_INIT 21
#define EVT_SHOW 23
#define EVT_KEYPRESS 25
#define EVT_POINTERUP 29

#define BLACK 0x000000
#define DGRAY 0x555555
#define WHITE 0xffffff
#define ALIGN_CENTER 2
#define VALIGN_MIDDLE 32
#define PANEL_DISABLED 0
#define FONT_STD 0

// Раскладка задана в тысячных долях экрана и совпадает с картинкой (screen.html).
#define ADDR_TOP 716    // строка адреса с цифрами
#define ADDR_H 44
#define BTN_LEFT 160    // зона кнопки «Готово», с запасом вокруг нарисованной
#define BTN_RIGHT 840
#define BTN_TOP 800
#define BTN_BOTTOM 950

static const char *image_dir = ".";
static const char *address = "";

static void draw(void) {
    int w = ScreenWidth(), h = ScreenHeight();
    ClearScreen();

    // Картинка с русским текстом для русского и близких языков, иначе с английским.
    const char *lang = currentLang();
    int ru = lang && (!strncmp(lang, "ru", 2) || !strncmp(lang, "uk", 2) || !strncmp(lang, "ua", 2) ||
                      !strncmp(lang, "be", 2) || !strncmp(lang, "kk", 2));
    char image_path[512];
    snprintf(image_path, sizeof image_path, "%s/screen-%s.png", image_dir, ru ? "ru" : "en");
    ibitmap *bmp = LoadPNG(image_path, 0);
    if (bmp) {
        if (bmp->width == w && bmp->height == h)
            DrawBitmap(0, 0, bmp);
        else
            StretchBitmap(0, 0, w, h, bmp, 0);
    }

    ifont *font = OpenFont(iv_get_default_font(FONT_STD), h / 36, 1);
    if (font) {
        if (!bmp) {
            // Картинки нет: рисуем самое необходимое сами.
            SetFont(font, BLACK);
            DrawTextRect(0, h * 300 / 1000, w, h * 60 / 1000, "Weahsync", ALIGN_CENTER | VALIGN_MIDDLE);
            int bx = w * 250 / 1000, by = h * 840 / 1000, bw = w * 500 / 1000, bh = h * 80 / 1000;
            DrawRect(bx, by, bw, bh, BLACK);
            DrawTextRect(bx, by, bw, bh, "OK", ALIGN_CENTER | VALIGN_MIDDLE);
        }
        SetFont(font, DGRAY);
        DrawTextRect(0, h * ADDR_TOP / 1000, w, h * ADDR_H / 1000, address, ALIGN_CENTER | VALIGN_MIDDLE);
    }
    FullUpdate();
}

static int handler(int type, int par1, int par2) {
    switch (type) {
    case EVT_INIT:
        SetPanelType(PANEL_DISABLED);
        break;
    case EVT_SHOW:
        draw();
        break;
    case EVT_POINTERUP: {
        int w = ScreenWidth(), h = ScreenHeight();
        if (par1 >= w * BTN_LEFT / 1000 && par1 <= w * BTN_RIGHT / 1000 &&
            par2 >= h * BTN_TOP / 1000 && par2 <= h * BTN_BOTTOM / 1000)
            CloseApp();
        break;
    }
    case EVT_KEYPRESS:
        CloseApp();
        break;
    }
    return 0;
}

int main(int argc, char **argv) {
    if (argc > 1) image_dir = argv[1];
    if (argc > 2) address = argv[2];
    InkViewMain(handler);
    return 0;
}
