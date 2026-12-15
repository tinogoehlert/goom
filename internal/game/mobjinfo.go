package game

import . "github.com/tinogoehlert/goom/internal/fixed"

// MobjType indexes mobjInfo.
type MobjType int

// Thing types referenced by code.
const (
	MTPlayer MobjType = iota
	MTPossessed
	MTShotguy
	MTVile
	MTFire
	MTUndead
	MTTracer
	MTSmoke
	MTFatso
	MTFatShot
	MTChainguy
	MTTroop
	MTSergeant
	MTShadows
	MTHead
	MTBruiser
	MTBruiserShot
	MTKnight
	MTSkull
	MTSpider
	MTBaby
	MTCyborg
	MTPain
	MTWolfSS
	MTKeen
	MTBossBrain
	MTBossSpit
	MTBossTarget
	MTSpawnShot
	MTSpawnFire
	MTBarrel
	MTTroopShot
	MTHeadShot
	MTRocket
	MTPlasma
	MTBFG
	MTArachPlaz
	MTPuff
	MTBlood
	MTTFog
	MTIFog
	MTTeleportMan
	MTExtraBFG
	MTClip // first entry of the remaining (item) table, see buildMobjInfo
)

// thing describes one mobjinfo entry in compact form.
type thing struct {
	name                                       string
	ednum                                      int
	spawn, see, pain, melee, missile, death    string
	xdeath, raise                              string
	health, reaction, painChance, mass, damage int
	speed                                      Fixed
	radius, height                             int
	seeSound, attackSound, painSound           string
	deathSound, activeSound                    string
	flags                                      int
}

const (
	monster = MFSolid | MFShootable | MFCountKill
	missile = MFNoBlockmap | MFMissile | MFDropOff | MFNoGravity
	effect  = MFNoBlockmap | MFNoGravity
)

var thingTable = []thing{
	{name: "PLAYER", ednum: -1, spawn: "PLAY", see: "PLAY_RUN1", pain: "PLAY_PAIN", missile: "PLAY_ATK1", death: "PLAY_DIE1", xdeath: "PLAY_XDIE1",
		health: 100, painChance: 255, radius: 16, height: 56, mass: 100, painSound: "plpain", deathSound: "pldeth",
		flags: MFSolid | MFShootable | MFDropOff | MFPickup | MFNotDMatch},
	{name: "POSSESSED", ednum: 3004, spawn: "POSS_STND", see: "POSS_RUN1", pain: "POSS_PAIN", missile: "POSS_ATK1", death: "POSS_DIE1", xdeath: "POSS_XDIE1", raise: "POSS_RAISE1",
		health: 20, reaction: 8, painChance: 200, speed: 8, radius: 20, height: 56, mass: 100,
		seeSound: "posit1", attackSound: "pistol", painSound: "popain", deathSound: "podth1", activeSound: "posact", flags: monster},
	{name: "SHOTGUY", ednum: 9, spawn: "SPOS_STND", see: "SPOS_RUN1", pain: "SPOS_PAIN", missile: "SPOS_ATK1", death: "SPOS_DIE1", xdeath: "SPOS_XDIE1", raise: "SPOS_RAISE1",
		health: 30, reaction: 8, painChance: 170, speed: 8, radius: 20, height: 56, mass: 100,
		seeSound: "posit2", painSound: "popain", deathSound: "podth2", activeSound: "posact", flags: monster},
	{name: "VILE", ednum: 64, spawn: "VILE_STND", see: "VILE_RUN1", pain: "VILE_PAIN", missile: "VILE_ATK1", death: "VILE_DIE1",
		health: 700, reaction: 8, painChance: 10, speed: 15, radius: 20, height: 56, mass: 500,
		seeSound: "vilsit", painSound: "vipain", deathSound: "vildth", activeSound: "vilact", flags: monster},
	{name: "FIRE", ednum: -1, spawn: "FIRE1", radius: 20, height: 16, mass: 100, flags: effect},
	{name: "UNDEAD", ednum: 66, spawn: "SKEL_STND", see: "SKEL_RUN1", pain: "SKEL_PAIN", melee: "SKEL_FIST1", missile: "SKEL_MISS1", death: "SKEL_DIE1", raise: "SKEL_RAISE1",
		health: 300, reaction: 8, painChance: 100, speed: 10, radius: 20, height: 56, mass: 500,
		seeSound: "skesit", painSound: "popain", deathSound: "skedth", activeSound: "skeact", flags: monster},
	{name: "TRACER", ednum: -1, spawn: "TRACER", death: "TRACEEXP1", speed: 10 * One, radius: 11, height: 8, mass: 100, damage: 10,
		seeSound: "skeatk", deathSound: "barexp", flags: missile},
	{name: "SMOKE", ednum: -1, spawn: "SMOKE1", radius: 20, height: 16, mass: 100, flags: effect},
	{name: "FATSO", ednum: 67, spawn: "FATT_STND", see: "FATT_RUN1", pain: "FATT_PAIN", missile: "FATT_ATK1", death: "FATT_DIE1", raise: "FATT_RAISE1",
		health: 600, reaction: 8, painChance: 80, speed: 8, radius: 48, height: 64, mass: 1000,
		seeSound: "mansit", painSound: "mnpain", deathSound: "mandth", activeSound: "posact", flags: monster},
	{name: "FATSHOT", ednum: -1, spawn: "FATSHOT1", death: "FATSHOTX1", speed: 20 * One, radius: 6, height: 8, mass: 100, damage: 8,
		seeSound: "firsht", deathSound: "firxpl", flags: missile},
	{name: "CHAINGUY", ednum: 65, spawn: "CPOS_STND", see: "CPOS_RUN1", pain: "CPOS_PAIN", missile: "CPOS_ATK1", death: "CPOS_DIE1", xdeath: "CPOS_XDIE1", raise: "CPOS_RAISE1",
		health: 70, reaction: 8, painChance: 170, speed: 8, radius: 20, height: 56, mass: 100,
		seeSound: "posit2", painSound: "popain", deathSound: "podth2", activeSound: "posact", flags: monster},
	{name: "TROOP", ednum: 3001, spawn: "TROO_STND", see: "TROO_RUN1", pain: "TROO_PAIN", melee: "TROO_ATK1", missile: "TROO_ATK1", death: "TROO_DIE1", xdeath: "TROO_XDIE1", raise: "TROO_RAISE1",
		health: 60, reaction: 8, painChance: 200, speed: 8, radius: 20, height: 56, mass: 100,
		seeSound: "bgsit1", painSound: "popain", deathSound: "bgdth1", activeSound: "bgact", flags: monster},
	{name: "SERGEANT", ednum: 3002, spawn: "SARG_STND", see: "SARG_RUN1", pain: "SARG_PAIN", melee: "SARG_ATK1", death: "SARG_DIE1", raise: "SARG_RAISE1",
		health: 150, reaction: 8, painChance: 180, speed: 10, radius: 30, height: 56, mass: 400,
		seeSound: "sgtsit", attackSound: "sgtatk", painSound: "dmpain", deathSound: "sgtdth", activeSound: "dmact", flags: monster},
	{name: "SHADOWS", ednum: 58, spawn: "SARG_STND", see: "SARG_RUN1", pain: "SARG_PAIN", melee: "SARG_ATK1", death: "SARG_DIE1", raise: "SARG_RAISE1",
		health: 150, reaction: 8, painChance: 180, speed: 10, radius: 30, height: 56, mass: 400,
		seeSound: "sgtsit", attackSound: "sgtatk", painSound: "dmpain", deathSound: "sgtdth", activeSound: "dmact", flags: monster | MFShadow},
	{name: "HEAD", ednum: 3005, spawn: "HEAD_STND", see: "HEAD_RUN1", pain: "HEAD_PAIN", missile: "HEAD_ATK1", death: "HEAD_DIE1", raise: "HEAD_RAISE1",
		health: 400, reaction: 8, painChance: 128, speed: 8, radius: 31, height: 56, mass: 400,
		seeSound: "cacsit", painSound: "dmpain", deathSound: "cacdth", activeSound: "dmact", flags: monster | MFFloat | MFNoGravity},
	{name: "BRUISER", ednum: 3003, spawn: "BOSS_STND", see: "BOSS_RUN1", pain: "BOSS_PAIN", melee: "BOSS_ATK1", missile: "BOSS_ATK1", death: "BOSS_DIE1", raise: "BOSS_RAISE1",
		health: 1000, reaction: 8, painChance: 50, speed: 8, radius: 24, height: 64, mass: 1000,
		seeSound: "brssit", painSound: "dmpain", deathSound: "brsdth", activeSound: "dmact", flags: monster},
	{name: "BRUISERSHOT", ednum: -1, spawn: "BRBALL1", death: "BRBALLX1", speed: 15 * One, radius: 6, height: 8, mass: 100, damage: 8,
		seeSound: "firsht", deathSound: "firxpl", flags: missile},
	{name: "KNIGHT", ednum: 69, spawn: "BOS2_STND", see: "BOS2_RUN1", pain: "BOS2_PAIN", melee: "BOS2_ATK1", missile: "BOS2_ATK1", death: "BOS2_DIE1", raise: "BOS2_RAISE1",
		health: 500, reaction: 8, painChance: 50, speed: 8, radius: 24, height: 64, mass: 1000,
		seeSound: "kntsit", painSound: "dmpain", deathSound: "kntdth", activeSound: "dmact", flags: monster},
	{name: "SKULL", ednum: 3006, spawn: "SKULL_STND", see: "SKULL_RUN1", pain: "SKULL_PAIN", missile: "SKULL_ATK1", death: "SKULL_DIE1",
		health: 100, reaction: 8, painChance: 256, speed: 8, radius: 16, height: 56, mass: 50, damage: 3,
		attackSound: "sklatk", painSound: "dmpain", deathSound: "firxpl", activeSound: "dmact", flags: MFSolid | MFShootable | MFFloat | MFNoGravity},
	{name: "SPIDER", ednum: 7, spawn: "SPID_STND", see: "SPID_RUN1", pain: "SPID_PAIN", missile: "SPID_ATK1", death: "SPID_DIE1",
		health: 3000, reaction: 8, painChance: 40, speed: 12, radius: 128, height: 100, mass: 1000,
		seeSound: "spisit", attackSound: "shotgn", painSound: "dmpain", deathSound: "spidth", activeSound: "dmact", flags: monster},
	{name: "BABY", ednum: 68, spawn: "BSPI_STND", see: "BSPI_SIGHT", pain: "BSPI_PAIN", missile: "BSPI_ATK1", death: "BSPI_DIE1", raise: "BSPI_RAISE1",
		health: 500, reaction: 8, painChance: 128, speed: 12, radius: 64, height: 64, mass: 600,
		seeSound: "bspsit", painSound: "dmpain", deathSound: "bspdth", activeSound: "bspact", flags: monster},
	{name: "CYBORG", ednum: 16, spawn: "CYBER_STND", see: "CYBER_RUN1", pain: "CYBER_PAIN", missile: "CYBER_ATK1", death: "CYBER_DIE1",
		health: 4000, reaction: 8, painChance: 20, speed: 16, radius: 40, height: 110, mass: 1000,
		seeSound: "cybsit", painSound: "dmpain", deathSound: "cybdth", activeSound: "dmact", flags: monster},
	{name: "PAIN", ednum: 71, spawn: "PAIN_STND", see: "PAIN_RUN1", pain: "PAIN_PAIN", missile: "PAIN_ATK1", death: "PAIN_DIE1", raise: "PAIN_RAISE1",
		health: 400, reaction: 8, painChance: 128, speed: 8, radius: 31, height: 56, mass: 400,
		seeSound: "pesit", painSound: "pepain", deathSound: "pedth", activeSound: "dmact", flags: monster | MFFloat | MFNoGravity},
	{name: "WOLFSS", ednum: 84, spawn: "SSWV_STND", see: "SSWV_RUN1", pain: "SSWV_PAIN", missile: "SSWV_ATK1", death: "SSWV_DIE1", xdeath: "SSWV_XDIE1", raise: "SSWV_RAISE1",
		health: 50, reaction: 8, painChance: 170, speed: 8, radius: 20, height: 56, mass: 100,
		seeSound: "sssit", painSound: "popain", deathSound: "ssdth", activeSound: "posact", flags: monster},
	{name: "KEEN", ednum: 72, spawn: "KEENSTND", pain: "KEENPAIN", death: "COMMKEEN",
		health: 100, reaction: 8, painChance: 256, radius: 16, height: 72, mass: 10000000,
		painSound: "keenpn", deathSound: "keendt", flags: monster | MFSpawnCeiling | MFNoGravity},
	{name: "BOSSBRAIN", ednum: 88, spawn: "BRAIN", pain: "BRAIN_PAIN", death: "BRAIN_DIE1",
		health: 250, reaction: 8, painChance: 255, radius: 16, height: 16, mass: 10000000,
		painSound: "bospn", deathSound: "bosdth", flags: MFSolid | MFShootable},
	{name: "BOSSSPIT", ednum: 89, spawn: "BRAINEYE", see: "BRAINEYESEE", health: 1000, reaction: 8, radius: 20, height: 32, mass: 100,
		flags: MFNoBlockmap | MFNoSector},
	{name: "BOSSTARGET", ednum: 87, spawn: "NULL", health: 1000, reaction: 8, radius: 20, height: 32, mass: 100,
		flags: MFNoBlockmap | MFNoSector},
	{name: "SPAWNSHOT", ednum: -1, spawn: "SPAWN1", speed: 10 * One, radius: 6, height: 32, mass: 100, damage: 3,
		seeSound: "bospit", deathSound: "firxpl", flags: missile | MFNoClip},
	{name: "SPAWNFIRE", ednum: -1, spawn: "SPAWNFIRE1", radius: 20, height: 16, mass: 100, flags: effect},
	{name: "BARREL", ednum: 2035, spawn: "BAR1", death: "BEXP", health: 20, reaction: 8, radius: 10, height: 42, mass: 100,
		deathSound: "barexp", flags: MFSolid | MFShootable | MFNoBlood},
	{name: "TROOPSHOT", ednum: -1, spawn: "TBALL1", death: "TBALLX1", speed: 10 * One, radius: 6, height: 8, mass: 100, damage: 3,
		seeSound: "firsht", deathSound: "firxpl", flags: missile},
	{name: "HEADSHOT", ednum: -1, spawn: "RBALL1", death: "RBALLX1", speed: 10 * One, radius: 6, height: 8, mass: 100, damage: 5,
		seeSound: "firsht", deathSound: "firxpl", flags: missile},
	{name: "ROCKET", ednum: -1, spawn: "ROCKET", death: "EXPLODE1", speed: 20 * One, radius: 11, height: 8, mass: 100, damage: 20,
		seeSound: "rlaunc", deathSound: "barexp", flags: missile},
	{name: "PLASMA", ednum: -1, spawn: "PLASBALL", death: "PLASEXP", speed: 25 * One, radius: 13, height: 8, mass: 100, damage: 5,
		seeSound: "plasma", deathSound: "firxpl", flags: missile},
	{name: "BFG", ednum: -1, spawn: "BFGSHOT", death: "BFGLAND", speed: 25 * One, radius: 13, height: 8, mass: 100, damage: 100,
		deathSound: "rxplod", flags: missile},
	{name: "ARACHPLAZ", ednum: -1, spawn: "ARACH_PLAZ", death: "ARACH_PLEX", speed: 25 * One, radius: 13, height: 8, mass: 100, damage: 5,
		seeSound: "plasma", deathSound: "firxpl", flags: missile},
	{name: "PUFF", ednum: -1, spawn: "PUFF1", radius: 20, height: 16, mass: 100, flags: effect},
	{name: "BLOOD", ednum: -1, spawn: "BLOOD1", radius: 20, height: 16, mass: 100, flags: MFNoBlockmap},
	{name: "TFOG", ednum: -1, spawn: "TFOG", radius: 20, height: 16, mass: 100, flags: effect},
	{name: "IFOG", ednum: -1, spawn: "IFOG", radius: 20, height: 16, mass: 100, flags: effect},
	{name: "TELEPORTMAN", ednum: 14, spawn: "NULL", radius: 20, height: 16, mass: 100, flags: MFNoBlockmap | MFNoSector},
	{name: "EXTRABFG", ednum: -1, spawn: "BFGEXP", radius: 20, height: 16, mass: 100, flags: effect},
}

// items and decorations: name, doomednum, spawn state, radius, height, flags
type deco struct {
	name   string
	ednum  int
	spawn  string
	radius int
	height int
	flags  int
}

const (
	item    = MFSpecial
	counted = MFSpecial | MFCountItem
	hanging = MFSolid | MFSpawnCeiling | MFNoGravity
)

var decoTable = []deco{
	{"CLIP", 2007, "CLIP", 20, 16, item},
	{"ARMOR1", 2018, "ARM1", 20, 16, item},
	{"ARMOR2", 2019, "ARM2", 20, 16, item},
	{"HEALTHBONUS", 2014, "BON1", 20, 16, counted},
	{"ARMORBONUS", 2015, "BON2", 20, 16, counted},
	{"BLUECARD", 5, "BKEY", 20, 16, item | MFNotDMatch},
	{"REDCARD", 13, "RKEY", 20, 16, item | MFNotDMatch},
	{"YELLOWCARD", 6, "YKEY", 20, 16, item | MFNotDMatch},
	{"YELLOWSKULL", 39, "YSKULL", 20, 16, item | MFNotDMatch},
	{"REDSKULL", 38, "RSKULL", 20, 16, item | MFNotDMatch},
	{"BLUESKULL", 40, "BSKULL", 20, 16, item | MFNotDMatch},
	{"STIMPACK", 2011, "STIM", 20, 16, item},
	{"MEDIKIT", 2012, "MEDI", 20, 16, item},
	{"SOULSPHERE", 2013, "SOUL", 20, 16, counted},
	{"INVULNERABILITY", 2022, "PINV", 20, 16, counted},
	{"BERSERK", 2023, "PSTR", 20, 16, counted},
	{"INVISIBILITY", 2024, "PINS", 20, 16, counted},
	{"RADSUIT", 2025, "SUIT", 20, 16, item},
	{"ALLMAP", 2026, "PMAP", 20, 16, counted},
	{"LIGHTAMP", 2045, "PVIS", 20, 16, counted},
	{"MEGASPHERE", 83, "MEGA", 20, 16, counted},
	{"AMMOBOX", 2048, "AMMO", 20, 16, item},
	{"ROCKETAMMO", 2010, "ROCK", 20, 16, item},
	{"ROCKETBOX", 2046, "BROK", 20, 16, item},
	{"CELL", 2047, "CELL", 20, 16, item},
	{"CELLPACK", 17, "CELP", 20, 16, item},
	{"SHELLS", 2008, "SHEL", 20, 16, item},
	{"SHELLBOX", 2049, "SBOX", 20, 16, item},
	{"BACKPACK", 8, "BPAK", 20, 16, item},
	{"BFG9000", 2006, "BFUG", 20, 16, item},
	{"CHAINGUN", 2002, "MGUN", 20, 16, item},
	{"CHAINSAW", 2005, "CSAW", 20, 16, item},
	{"ROCKETLAUNCHER", 2003, "LAUN", 20, 16, item},
	{"PLASMAGUN", 2004, "PLAS", 20, 16, item},
	{"SHOTGUN", 2001, "SHOT", 20, 16, item},
	{"SUPERSHOTGUN", 82, "SHOT2", 20, 16, item},
	{"TECHLAMP", 85, "TECHLAMP", 16, 16, MFSolid},
	{"TECH2LAMP", 86, "TECH2LAMP", 16, 16, MFSolid},
	{"COLUMN", 2028, "COLU", 16, 16, MFSolid},
	{"TALLGRNCOL", 30, "TALLGRNCOL", 16, 16, MFSolid},
	{"SHRTGRNCOL", 31, "SHRTGRNCOL", 16, 16, MFSolid},
	{"TALLREDCOL", 32, "TALLREDCOL", 16, 16, MFSolid},
	{"SHRTREDCOL", 33, "SHRTREDCOL", 16, 16, MFSolid},
	{"SKULLCOL", 37, "SKULLCOL", 16, 16, MFSolid},
	{"HEARTCOL", 36, "HEARTCOL", 16, 16, MFSolid},
	{"EVILEYE", 41, "EVILEYE", 16, 16, MFSolid},
	{"FLOATSKULL", 42, "FLOATSKULL", 16, 16, MFSolid},
	{"TORCHTREE", 43, "TORCHTREE", 16, 16, MFSolid},
	{"BLUETORCH", 44, "BLUETORCH", 16, 16, MFSolid},
	{"GREENTORCH", 45, "GREENTORCH", 16, 16, MFSolid},
	{"REDTORCH", 46, "REDTORCH", 16, 16, MFSolid},
	{"BTORCHSHRT", 55, "BTORCHSHRT", 16, 16, MFSolid},
	{"GTORCHSHRT", 56, "GTORCHSHRT", 16, 16, MFSolid},
	{"RTORCHSHRT", 57, "RTORCHSHRT", 16, 16, MFSolid},
	{"STALAGTITE", 47, "STALAGTITE", 16, 16, MFSolid},
	{"TECHPILLAR", 48, "TECHPILLAR", 16, 16, MFSolid},
	{"CANDLESTICK", 34, "CANDLESTIK", 20, 16, 0},
	{"CANDELABRA", 35, "CANDELABRA", 16, 16, MFSolid},
	{"BLOODYTWITCH", 49, "BLOODYTWITCH", 16, 68, hanging},
	{"MEAT2", 50, "MEAT2", 16, 84, hanging},
	{"MEAT3", 51, "MEAT3", 16, 84, hanging},
	{"MEAT4", 52, "MEAT4", 16, 68, hanging},
	{"MEAT5", 53, "MEAT5", 16, 52, hanging},
	{"NSMEAT2", 59, "MEAT2", 20, 84, MFSpawnCeiling | MFNoGravity},
	{"NSMEAT4", 60, "MEAT4", 20, 68, MFSpawnCeiling | MFNoGravity},
	{"NSMEAT3", 61, "MEAT3", 20, 52, MFSpawnCeiling | MFNoGravity},
	{"NSMEAT5", 62, "MEAT5", 20, 52, MFSpawnCeiling | MFNoGravity},
	{"NSTWITCH", 63, "BLOODYTWITCH", 20, 68, MFSpawnCeiling | MFNoGravity},
	{"DEADCACO", 22, "HEAD_DIE6", 20, 16, 0},
	{"DEADPLAYER", 15, "PLAY_DIE7", 20, 16, 0},
	{"DEADZOMBIE", 18, "POSS_DIE5", 20, 16, 0},
	{"DEADDEMON", 21, "SARG_DIE6", 20, 16, 0},
	{"DEADSOUL", 23, "SKULL_DIE6", 20, 16, 0},
	{"DEADIMP", 20, "TROO_DIE5", 20, 16, 0},
	{"DEADSERGEANT", 19, "SPOS_DIE5", 20, 16, 0},
	{"GIBBEDPLAYER", 10, "PLAY_XDIE9", 20, 16, 0},
	{"GIBBEDPLAYER2", 12, "PLAY_XDIE9", 20, 16, 0},
	{"HEADSONSTICK", 28, "HEADSONSTICK", 16, 16, MFSolid},
	{"GIBS", 24, "GIBS", 20, 16, 0},
	{"HEADONASTICK", 27, "HEADONASTICK", 16, 16, MFSolid},
	{"HEADCANDLES", 29, "HEADCANDLES", 16, 16, MFSolid},
	{"DEADSTICK", 25, "DEADSTICK", 16, 16, MFSolid},
	{"LIVESTICK", 26, "LIVESTICK", 16, 16, MFSolid},
	{"BIGTREE", 54, "BIGTREE", 32, 16, MFSolid},
	{"BURNINGBARREL", 70, "BBAR1", 16, 16, MFSolid},
	{"HANGNOGUTS", 73, "HANGNOGUTS", 16, 88, hanging},
	{"HANGBNOBRAIN", 74, "HANGBNOBRAIN", 16, 88, hanging},
	{"HANGTLOOKDN", 75, "HANGTLOOKDN", 16, 64, hanging},
	{"HANGTSKULL", 76, "HANGTSKULL", 16, 64, hanging},
	{"HANGTLOOKUP", 77, "HANGTLOOKUP", 16, 64, hanging},
	{"HANGTNOBRAIN", 78, "HANGTNOBRAIN", 16, 64, hanging},
	{"COLONGIBS", 79, "COLONGIBS", 20, 16, MFNoBlockmap},
	{"SMALLPOOL", 80, "SMALLPOOL", 20, 16, MFNoBlockmap},
	{"BRAINSTEM", 81, "BRAINSTEM", 20, 16, MFNoBlockmap},
}

var (
	edNumIndex = map[int]MobjType{}
	typeByName = map[string]MobjType{}
)

func buildMobjInfo() {
	for _, t := range thingTable {
		speed := t.speed
		if speed < One {
			speed = t.speed // monsters move in whole units per step
		}
		mi := &MobjInfo{
			Name: t.name, DoomEdNum: t.ednum, Spawn: st(t.spawn), See: st(t.see), Pain: st(t.pain),
			Melee: st(t.melee), Missile: st(t.missile), Death: st(t.death), XDeath: st(t.xdeath), Raise: st(t.raise),
			Health: t.health, ReactionTime: t.reaction, PainChance: t.painChance, Mass: t.mass, Damage: t.damage,
			Speed: speed, Radius: Int(t.radius), Height: Int(t.height),
			SeeSound: t.seeSound, AttackSound: t.attackSound, PainSound: t.painSound,
			DeathSound: t.deathSound, ActiveSound: t.activeSound, Flags: t.flags,
		}
		mobjInfo = append(mobjInfo, mi)
	}
	for _, d := range decoTable {
		mobjInfo = append(mobjInfo, &MobjInfo{
			Name: d.name, DoomEdNum: d.ednum, Spawn: st(d.spawn), Health: 1000, ReactionTime: 8,
			Radius: Int(d.radius), Height: Int(d.height), Mass: 100, Flags: d.flags,
		})
	}
	for i, mi := range mobjInfo {
		if mi.DoomEdNum > 0 {
			edNumIndex[mi.DoomEdNum] = MobjType(i)
		}
		typeByName[mi.Name] = MobjType(i)
	}
}

func TypeByName(name string) MobjType { return typeByName[name] }
