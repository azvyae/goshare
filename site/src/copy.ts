// Every sentence of the site. Text between backticks becomes code.
import { type Kind, type Lang, type PageKey, VERSION } from "./site";

interface Help {
    title: string;
    body: string[];
    code?: string;
}

export interface Copy {
    pages: Record<PageKey | "lost", { title: string; description: string }>;
    nav: Record<PageKey, string>;
    skip: string;
    menu: string;
    language: string;
    copy: string;
    copied: string;
    /** The two halves of the headline: the phone's side and the computer's. */
    h1: [string, string];
    lead: string;
    download: string;
    /** The button that knows the visitor's system; its name follows `for`. */
    pick: { for: string; others: string; started: string };
    source: string;
    facts: string;
    demo: {
        label: string;
        hint: string;
        throw: string;
        waiting: string;
        asks: string;
        sending: string;
        sent: string;
        declined: string;
    };
    receive: { title: string; steps: string[]; alt: string };
    send: { title: string; steps: string[]; alt: string };
    carry: { title: string; items: [string, string][] };
    shell: { title: string; body: string };
    get: { title: string; body: string; all: string };
    guides: { title: string; lead: string; h1: string; short: string; contents: string; next: string; updated: string };
    kofi: string;
    faq: { title: string; items: [string, string][] };
    install: {
        title: string;
        lead: string;
        systems: Record<Kind, string>;
        then: string;
        /** The same for Windows, where the installer is run by hand. */
        thenWindows: string;
        windows: string[];
        afterTitle: string;
        after: string[];
        needsTitle: string;
        needs: string[];
        checkTitle: string;
        check: string;
        removeTitle: string;
        remove: string;
        removeWindows: string;
        sourceTitle: string;
        build: string;
    };
    help: { title: string; lead: string; items: Help[]; still: string; report: string };
    lost: { title: string; body: string; home: string };
    foot: { line: string; changes: string; license: string; by: string; report: string; mark: string };
}

const CLI = `goshare-cli list
goshare-cli send -to Phone foto.jpg
goshare-cli send -to Phone -text "https://azvya.dev"
goshare-cli receive -dir ~/Downloads`;
export const SHELL: Record<Lang, string> = { id: CLI, en: CLI.replace("foto.jpg", "photo.jpg") };

const FIREWALL = `# Ubuntu, Debian (ufw)
sudo ufw allow 53601/tcp

# Fedora (firewalld)
sudo firewall-cmd --permanent --add-service=mdns --add-port=53601/tcp
sudo firewall-cmd --reload`;

export const COPY: Record<Lang, Copy> = {
    id: {
        pages: {
            home: {
                title: "GoShare, Quick Share di Linux",
                description:
                    "Kirim foto, file, link, dan teks antara Linux atau Windows dan HP Android lewat Quick Share. Di HP nggak perlu install apa-apa. Gratis dan open source.",
            },
            install: {
                title: "Unduh GoShare untuk Ubuntu, Fedora, Arch, dan Windows",
                description:
                    "Unduh paket Linux atau installer Windows, pasang, lalu laptop lu muncul di Quick Share HP Android. Ada juga syarat sistem dan cara menghapusnya.",
            },
            guides: {
                title: "Panduan kirim file antara HP Android dan laptop",
                description:
                    "Sepuluh panduan kirim file antara HP Android dan laptop: Quick Share, kabel data, Bluetooth, file besar, dan foto yang tetap tajam setelah dikirim.",
            },
            help: {
                title: "HP nggak nemu laptop di Quick Share? Cek ini",
                description:
                    "Yang perlu dicek waktu HP Android dan laptop Linux nggak saling ketemu di Quick Share: jaringan Wi-Fi, firewall, Bluetooth, dan setelan di HP.",
            },
            lost: { title: "Halamannya nggak ada, GoShare", description: "Halaman ini nggak ada di situs GoShare. Mulai lagi dari beranda." },
        },
        nav: { home: "Beranda", install: "Unduh", guides: "Panduan", help: "Bantuan" },
        skip: "Langsung ke isi",
        menu: "Menu",
        language: "Bahasa",
        copy: "Salin",
        copied: "Tersalin",
        h1: ["Quick Share", "di Linux"],
        lead: "Kirim foto, file, link, dan teks antara laptop Linux dan HP Android. Di HP nggak perlu install apa-apa, karena Quick Share-nya udah ada di sana. iPhone juga bisa, lewat AirDrop. Sekarang ada versi Windows-nya juga, tapi belum dengan AirDrop.",
        download: "Unduh GoShare",
        pick: { for: "Unduh untuk", others: "Pilih sistem lain", started: "Unduhan dimulai. Kalau nggak muncul, klik tombolnya lagi." },
        source: "Lihat kodenya",
        facts: "Gratis dan open source. Untuk Ubuntu, Debian, Fedora, Arch, dan Windows.",
        demo: {
            label: "Demo mengirim foto dari HP ke laptop",
            hint: "Lempar fotonya ke laptop",
            throw: "Kirim foto ke laptop",
            waiting: "Cocokkan PIN 9251",
            asks: "HP mau kirim foto. Terima di jendela GoShare.",
            sending: "Mengirim…",
            sent: "Terkirim",
            declined: "Ditolak",
        },
        receive: {
            title: "Dari HP ke laptop",
            steps: [
                "Buka foto atau file di HP, pilih Bagikan, lalu Quick Share.",
                "Pilih nama laptop lu.",
                "Cocokkan empat angka PIN di HP dan laptop, lalu klik Accept.",
            ],
            alt: "Jendela GoShare: dua file dari HP menunggu diterima dengan PIN 9251, tiga file sedang dikirim",
        },
        send: {
            title: "Dari laptop ke HP",
            steps: [
                "Taruh file atau folder di jendela GoShare.",
                "Di HP, buka Quick Share dan pilih Terima. Lalu pilih HP itu di laptop.",
                "Terima di HP. File-nya masuk ke folder unduhan.",
            ],
            alt: "Jendela GoShare memilih tujuan untuk Laporan Desember.pdf: HP, tablet, atau HP tanpa nama",
        },
        carry: {
            title: "Kecil, dan nggak ganggu",
            items: [
                ["Tanya dulu", "Sebelum ada yang disimpan, muncul notifikasi. Lu yang pilih terima atau tolak."],
                ["Tetap di jaringan lu", "File jalan langsung antara dua perangkat dan dienkripsi. Nggak lewat server siapa pun."],
                ["Siap dari login", "Bisa jalan otomatis waktu login dan nunggu di tray, jadi jendelanya nggak perlu dibuka."],
                ["Bisa sembunyi", "Laptop bisa kelihatan terus, kelihatan 10 menit aja, atau nggak kelihatan sama sekali."],
            ],
        },
        shell: {
            title: "Dari terminal juga bisa",
            body: "`goshare-cli` ikut terpasang. Cocok buat skrip, atau komputer yang nggak punya layar.",
        },
        get: {
            title: "Unduh buat laptop lu",
            body: "Satu paket, satu perintah.",
            all: "Lihat cara install-nya",
        },
        guides: {
            title: "Lagi cari cara kirim file?",
            lead: "Sepuluh panduan singkat, termasuk buat yang nggak pakai GoShare.",
            h1: "Panduan kirim file HP dan laptop",
            short: "Tiap halaman menjawab satu masalah. Banyak yang nggak butuh GoShare sama sekali, dan kalau cara lain lebih cocok, itu yang ditulis.",
            contents: "Di halaman ini",
            next: "Baca juga",
            updated: "Diperbarui",
        },
        kofi: "Traktir kopi di Ko-fi",
        faq: {
            title: "Yang sering ditanya",
            items: [
                ["Bisa buat iPhone?", "Bisa kalau laptop lu pakai Linux, lewat AirDrop. Syaratnya kartu Wi-Fi laptop lu mendukung, dan GoShare yang memeriksanya. Di banyak laptop Intel, Wi-Fi terputus selama AirDrop menyala. Versi Windows belum punya AirDrop."],
                ["Perlu internet?", "Nggak. Yang penting laptop dan HP ada di jaringan Wi-Fi yang sama."],
                ["Harus punya Bluetooth?", "Nggak wajib. Tapi tanpa Bluetooth, ada HP yang nggak nemu laptop lu."],
                ["Apa ini buatan Google?", "Bukan. GoShare ditulis ulang dari rquickshare, proyek open source, dan nggak ada hubungannya dengan Google. Quick Share adalah merek dagang Google."],
                ["Aplikasinya berbahasa Indonesia?", "Belum. Tulisan di jendela aplikasinya masih bahasa Inggris."],
            ],
        },
        install: {
            title: "Unduh GoShare",
            lead: "Di Linux, unduh paketnya lalu jalankan satu perintah di terminal. Di Windows, unduh installernya lalu buka.",
            systems: { deb: "Ubuntu dan Debian", rpm: "Fedora", arch: "Arch", windows: "Windows" },
            then: "Lalu jalankan ini",
            thenWindows: "Lalu buka file-nya",
            windows: [
                "Buka `GoShare-" + VERSION + "-setup.exe` dari folder unduhan.",
                "Installernya belum ditandatangani, jadi Windows bisa menahannya. Klik More info, lalu Run anyway.",
                "Klik Yes waktu diminta izin administrator. Izin itu dipakai supaya firewall mengizinkan HP lu masuk.",
            ],
            afterTitle: "Setelah terpasang",
            after: [
                "Buka GoShare dari menu aplikasi atau menu Start.",
                "Di HP, buka satu foto, pilih Bagikan, lalu Quick Share. Nama laptop lu harusnya muncul.",
                "Mau GoShare siap sejak login? Nyalakan Start at Login di menu Preferences. Di Windows, namanya Start when I sign in di Settings.",
            ],
            needsTitle: "Yang dibutuhkan",
            needs: [
                "Komputer Intel atau AMD 64-bit. Paket untuk ARM belum ada.",
                "Ubuntu 26.04, Debian 13, Fedora 44, atau yang lebih baru. Arch yang sudah diperbarui juga bisa.",
                "Di Windows: Windows 11, atau Windows 10 versi 2004 ke atas. AirDrop belum ada di sini.",
                "Ubuntu 24.04 dan Linux Mint 22 belum bisa, karena libadwaita di sana masih versi 1.5 dan GoShare butuh 1.6.",
            ],
            checkTitle: "Periksa unduhan",
            check: "Paketnya dibuat oleh GitHub Actions langsung dari kode yang terbuka. Dengan GitHub CLI, lu bisa memastikan file yang diunduh memang berasal dari sana:",
            removeTitle: "Menghapus GoShare",
            remove: "Setelan lu tetap ada di `~/.config/goshare`, atau `%AppData%\\goshare` di Windows. Hapus folder itu kalau sudah nggak dibutuhkan.",
            removeWindows: "Buka Settings, Apps, Installed apps, cari GoShare, lalu Uninstall.",
            sourceTitle: "Build sendiri",
            build: "Butuh Go 1.26 atau yang lebih baru, tanpa compiler C. Hasilnya paket yang sama dengan yang diunduh, termasuk AirDrop. Di Fedora dan Arch, pasang file .rpm atau .pkg.tar.zst dari folder `dist`.",
        },
        help: {
            title: "HP dan laptop nggak saling ketemu?",
            lead: "Biasanya penyebabnya salah satu dari ini. Cek satu-satu dari atas.",
            items: [
                {
                    title: "Pastikan jaringannya sama",
                    body: [
                        "Laptop dan HP harus ada di Wi-Fi yang sama. VPN di salah satunya juga bisa bikin mereka nggak saling lihat, jadi matikan dulu.",
                        "Wi-Fi tamu, kafe, kantor, dan kampus sering melarang perangkat saling terhubung. Coba pakai Wi-Fi rumah, atau hotspot dari HP lain.",
                    ],
                },
                {
                    title: "Cek siapa yang boleh melihat",
                    body: [
                        "Laptop nggak muncul di HP? Di bagian atas jendela GoShare, pilih Visible.",
                        "HP nggak muncul di laptop? Di HP, buka Quick Share dari menu geser atas dan pilih Terima. HP cuma kelihatan selama halaman itu terbuka.",
                    ],
                },
                {
                    title: "Nyalakan Bluetooth",
                    body: ["Sebagian HP baru mencari perangkat setelah menangkap sinyal Bluetooth dari laptop. Nyalakan di kedua perangkat."],
                },
                {
                    title: "Buka satu port di firewall",
                    body: [
                        "Di Windows, installernya sudah mengurus ini. Di Linux, GoShare biasanya memakai port yang berganti-ganti, jadi firewall yang aktif bisa memblokirnya. Tutup GoShare, tambahkan `\"port\": 53601` di `~/.config/goshare/config.json`, lalu izinkan port itu:",
                    ],
                    code: FIREWALL,
                },
                {
                    title: "Kalau HP-nya iPhone",
                    body: [
                        "Ini baru bisa di Linux. Nyalakan AirDrop di jendela GoShare. Di iPhone, buka Pusat Kontrol dan setel AirDrop ke Semua Orang selama 10 Menit. Biarkan layarnya menyala.",
                        "Kalau GoShare bilang kartu Wi-Fi-nya nggak bisa, pakai kabel atau LocalSend. Firewall lu aktif? Izinkan port TCP 8771 di antarmuka `awdl0`.",
                    ],
                },
                {
                    title: "Lihat apa yang terjadi",
                    body: ["Tutup GoShare sepenuhnya, lalu jalankan dari terminal. Semua yang terjadi di balik layar akan tampil di situ. Di Windows, catatannya selalu ada di `%LocalAppData%\\GoShare\\goshare.log`."],
                    code: "goshare --verbose",
                },
            ],
            still: "Masih belum ketemu? Laporkan di GitHub. Sertakan nama distro atau versi Windows, model HP, dan catatan dari langkah terakhir.",
            report: "Buat laporan",
        },
        lost: { title: "Halamannya nggak ada", body: "Alamatnya mungkin salah ketik, atau halamannya sudah pindah.", home: "Ke beranda" },
        foot: {
            line: "Kirim file antara laptop dan HP.",
            changes: "Perubahan",
            license: "Lisensi GPL-3.0",
            by: "Dibuat Azvya Erstevan",
            report: "Laporkan masalah",
            mark: "Quick Share adalah merek dagang Google, AirDrop merek dagang Apple. GoShare nggak ada hubungannya dengan keduanya.",
        },
    },
    en: {
        pages: {
            home: {
                title: "GoShare, Quick Share for Linux",
                description:
                    "Send photos, files, links and text between Linux or Windows and Android phones over Quick Share. Nothing to install on the phone. Free and open source.",
            },
            install: {
                title: "Install GoShare on Ubuntu, Fedora, Arch and Windows",
                description:
                    "Download the Linux package or the Windows installer, and your laptop shows up in Quick Share on Android. What it needs and how to remove it are here too.",
            },
            guides: {
                title: "Guides: files between Android and Linux",
                description:
                    "Ten guides to moving files between Android phones and Linux: Quick Share on Ubuntu and Mint, USB trouble, AirDrop alternatives, and the command line.",
            },
            help: {
                title: "Quick Share can't find your Linux laptop? Check these",
                description:
                    "What to check when an Android phone and a Linux laptop can't find each other over Quick Share: the Wi-Fi network, firewall, Bluetooth and phone settings.",
            },
            lost: { title: "This page does not exist, GoShare", description: "This page is not on the GoShare website. Start again from the home page." },
        },
        nav: { home: "Home", install: "Install", guides: "Guides", help: "Help" },
        skip: "Skip to content",
        menu: "Menu",
        language: "Language",
        copy: "Copy",
        copied: "Copied",
        h1: ["Quick Share", "for Linux"],
        lead: "Send photos, files, links and text between your Linux laptop and an Android phone. There is nothing to install on the phone, because Quick Share is already there. iPhones work too, over AirDrop. There is a Windows version now as well, without AirDrop so far.",
        download: "Get GoShare",
        pick: { for: "Download for", others: "Choose another system", started: "The download has started. If it hasn't, press the button again." },
        source: "See the code",
        facts: "Free and open source. For Ubuntu, Debian, Fedora, Arch and Windows.",
        demo: {
            label: "Demo of sending a photo from a phone to a laptop",
            hint: "Throw the photo at the laptop",
            throw: "Send the photo to the laptop",
            waiting: "Compare PIN 9251",
            asks: "The phone wants to send a photo. Accept it in the GoShare window.",
            sending: "Sending…",
            sent: "Sent",
            declined: "Declined",
        },
        receive: {
            title: "From phone to laptop",
            steps: [
                "Open a photo or file on the phone, choose Share, then Quick Share.",
                "Pick your laptop's name.",
                "Check that both screens show the same four-digit PIN, then click Accept.",
            ],
            alt: "The GoShare window: two files from a phone waiting to be accepted with PIN 9251, three files on their way out",
        },
        send: {
            title: "From laptop to phone",
            steps: [
                "Drop files or folders on the GoShare window.",
                "On the phone, open Quick Share and choose Receive. Then pick it on the laptop.",
                "Accept on the phone. The files land in its downloads.",
            ],
            alt: "The GoShare window choosing where to send Laporan Desember.pdf: a phone, a tablet or an unnamed phone",
        },
        carry: {
            title: "Small, and out of your way",
            items: [
                ["It asks first", "A notification appears before anything is saved. You accept or decline."],
                ["It stays on your network", "Files go straight from one device to the other, encrypted. They never pass through anyone's server."],
                ["Ready from login", "It can start when you log in and wait in the tray, so the window can stay closed."],
                ["It can hide", "Your laptop can be visible all the time, for 10 minutes, or not at all."],
            ],
        },
        shell: {
            title: "Works from a terminal too",
            body: "`goshare-cli` comes with it, for scripts and for computers without a screen.",
        },
        get: { title: "Put it on your laptop", body: "One package, one command.", all: "See how to install it" },
        guides: {
            title: "Just need to move a file?",
            lead: "Ten short guides, including for people who don't use GoShare.",
            h1: "Guides to moving files between Android and Linux",
            short: "Each page solves one problem. Many of them don't need GoShare at all, and where another tool does the job better, the page says so.",
            contents: "On this page",
            next: "Read next",
            updated: "Updated",
        },
        kofi: "Buy me a coffee on Ko-fi",
        faq: {
            title: "Common questions",
            items: [
                ["Does it work with an iPhone?", "Yes, from a Linux laptop, over AirDrop. Your laptop's Wi-Fi card has to support it, and GoShare tells you if it does. On many Intel laptops, Wi-Fi pauses while AirDrop is on. The Windows version has no AirDrop yet."],
                ["Does it need the internet?", "No. The laptop and the phone only have to be on the same Wi-Fi network."],
                ["Do I need Bluetooth?", "It is optional, but without it some phones will not find your laptop."],
                ["Is this made by Google?", "No. GoShare is a rewrite of rquickshare, an open source project, and is not connected to Google. Quick Share is a trademark of Google."],
            ],
        },
        install: {
            title: "Install GoShare",
            lead: "On Linux, download the package and run one command in a terminal. On Windows, download the installer and open it.",
            systems: { deb: "Ubuntu and Debian", rpm: "Fedora", arch: "Arch", windows: "Windows" },
            then: "Then run this",
            thenWindows: "Then open the file",
            windows: [
                "Open `GoShare-" + VERSION + "-setup.exe` in your downloads folder.",
                "The installer is not signed yet, so Windows may hold it back. Choose More info, then Run anyway.",
                "Choose Yes when it asks for administrator rights. It needs them to let phones through the firewall.",
            ],
            afterTitle: "Once it is installed",
            after: [
                "Open GoShare from the app menu or the Start menu.",
                "On the phone, open a photo, choose Share, then Quick Share. Your laptop's name should be there.",
                "Want it ready from login? Turn on Start at Login in Preferences. On Windows it is Start when I sign in, under Settings.",
            ],
            needsTitle: "What you need",
            needs: [
                "A 64-bit Intel or AMD computer. There is no package for ARM yet.",
                "Ubuntu 26.04, Debian 13, Fedora 44 or later. An up-to-date Arch works too.",
                "On Windows: Windows 11, or Windows 10 version 2004 or later. There is no AirDrop there yet.",
                "Ubuntu 24.04 and Linux Mint 22 will not work: their libadwaita is version 1.5 and GoShare needs 1.6.",
            ],
            checkTitle: "Check the download",
            check: "GitHub Actions builds the packages straight from the public code. With the GitHub CLI you can confirm that your file came from there:",
            removeTitle: "Remove GoShare",
            remove: "Your settings stay in `~/.config/goshare`, or `%AppData%\\goshare` on Windows. Delete that folder if you no longer need them.",
            removeWindows: "Open Settings, Apps, Installed apps, find GoShare, and choose Uninstall.",
            sourceTitle: "Build it yourself",
            build: "You need Go 1.26 or later, and no C compiler. You get the same package as the download, AirDrop included. On Fedora and Arch, install the .rpm or .pkg.tar.zst from the `dist` folder.",
        },
        help: {
            title: "Phone and laptop can't find each other?",
            lead: "It is usually one of these. Work down the list.",
            items: [
                {
                    title: "Use the same network",
                    body: [
                        "The laptop and the phone have to be on the same Wi-Fi. A VPN on either one can hide them from each other, so turn it off first.",
                        "Guest, café, office and campus Wi-Fi often keeps devices apart. Try your Wi-Fi at home, or a hotspot from another phone.",
                    ],
                },
                {
                    title: "Check who can see whom",
                    body: [
                        "Laptop missing on the phone? At the top of the GoShare window, choose Visible.",
                        "Phone missing on the laptop? On the phone, open Quick Share from the quick settings and choose Receive. It is only visible while that page is open.",
                    ],
                },
                {
                    title: "Turn on Bluetooth",
                    body: ["Some phones only start looking once they hear the laptop over Bluetooth. Turn it on on both."],
                },
                {
                    title: "Open one port in the firewall",
                    body: [
                        "On Windows the installer has done this. On Linux, GoShare normally uses a different port each time, so a firewall may block it. Quit GoShare, add `\"port\": 53601` to `~/.config/goshare/config.json`, then allow that port:",
                    ],
                    code: FIREWALL,
                },
                {
                    title: "If the phone is an iPhone",
                    body: [
                        "This only works on Linux so far. Turn on AirDrop in the GoShare window. On the iPhone, open Control Center and set AirDrop to Everyone for 10 Minutes. Keep its screen on.",
                        "If GoShare says the Wi-Fi card can't do it, use a cable or LocalSend. With a firewall on, allow TCP port 8771 on the interface `awdl0`.",
                    ],
                },
                {
                    title: "See what is happening",
                    body: ["Quit GoShare completely, then start it from a terminal. It prints everything it does. On Windows the log is always in `%LocalAppData%\\GoShare\\goshare.log`."],
                    code: "goshare --verbose",
                },
            ],
            still: "Still nothing? Report it on GitHub with your distro or Windows version, the phone model, and the log from the last step.",
            report: "Open a report",
        },
        lost: { title: "This page does not exist", body: "The address may be mistyped, or the page has moved.", home: "Go to the home page" },
        foot: {
            line: "Send files between laptops and phones.",
            changes: "Changelog",
            license: "GPL-3.0 license",
            by: "Made by Azvya Erstevan",
            report: "Report a problem",
            mark: "Quick Share is a trademark of Google, AirDrop one of Apple. GoShare is not connected to either.",
        },
    },
};
