# Porter

A travel router you build from a Raspberry Pi 5 and control from your
iPhone.

Plug it in at a hotel, café or Airbnb and it gives all your devices one
private Wi-Fi network of their own: it joins the venue's network (or a
wired port) for you, gets through the sign-in page once for everything,
and can send some or all of your traffic through your VPN.

<p>
<img src="docs/screenshots/overview.png" width="200" alt="Overview">
<img src="docs/screenshots/traffic.png" width="200" alt="Traffic">
<img src="docs/screenshots/flows.png" width="200" alt="Connections">
<img src="docs/screenshots/vpn.png" width="200" alt="VPN and rules">
</p>

- **Your own network anywhere.** The internet comes from a wired port,
  the venue's Wi-Fi or a phone on a USB cable, in the order you rank
  them; if the first stops working the router moves on to the next.
- **At home too.** On a fibre or DSL line it signs in to your provider
  with PPPoE, takes the internet under the VLAN ID the provider uses,
  and passes on the IPv6 addresses the provider gives out.
- **More than one network.** A second Wi-Fi name for guests or for work,
  on addresses of its own, kept apart from your devices if you like.
  Several of them over one cable to a managed switch or to access
  points (VLANs), and the printer and the TV on one still found from the
  phones on another.
- **Controlled from your phone, directly.** The app talks to the router
  over Bluetooth, or over your own network when the phone is on it, so
  it works whether or not anything has internet yet. No account, no
  cloud service: the router and the app are the only two parts.
- **Sign-in pages handled once.** One device signs in to the venue's
  network; every device behind the router is then online.
- **VPN with rules.** WireGuard or MPQUIC, with a kill switch. Send
  everything through it, or only certain devices, sites, countries or
  ports.
- **See and manage what is connected.** Per-device traffic, live
  connections, pause a device, block ads for the whole network, run a
  speed test.
- **Groups and schedules.** Put the children's devices in a group and
  they are offline at bedtime, by themselves, every night.
- **IPv6** works too, wherever the network the router joins offers it.

## What you need

- A **Raspberry Pi 5** with its power supply (any RAM size)
- A **microSD card**, 8 GB or larger
- An **iPhone** on iOS 17 or later
- A **Mac with Xcode 16** or later, to put the app on your phone
- Optional: an Ethernet cable to get online by wire, a USB Wi-Fi adapter
  for a second radio, your phone's USB cable to share its data, a
  micro-HDMI cable and keyboard for troubleshooting, and a small e-paper
  display that shows how the router is doing (see
  [A status display](#a-status-display))

## 1. Flash the router

1. Download `porter-<version>.img.xz` from the
   [latest release](https://github.com/ryanzhou/porter/releases/latest).
   (Or [build it yourself](docs/DEVELOPMENT.md).)
2. Open [Raspberry Pi Imager](https://www.raspberrypi.com/software/).
   Choose **Raspberry Pi 5**, then **Use custom** and select the
   `.img.xz` file, then your SD card. When asked about OS customisation,
   choose **No**.
3. Put the card in the Pi and plug in power.

After about a minute the green light blinks slowly: the router is waiting
to be set up.

## 2. Install the app on your iPhone

The app is installed from source with Xcode. A free Apple ID is enough;
you do not need a paid developer account.

1. Download this repository to your Mac and open Xcode.
2. In **Xcode → Settings → Accounts**, add your Apple ID.
3. In the `ios` folder, copy `Local.xcconfig.example` to
   `Local.xcconfig` and fill in the two values it describes: your Team ID
   and a bundle identifier of your own, such as `com.yourname.porter`.
   (Xcode shows your Team ID next to your account; the file itself
   explains where else to find it.)
4. Open `ios/Porter.xcodeproj`. Connect your iPhone with a cable, choose
   it at the top of the Xcode window, and press **Run** (▶).
5. The first time, your iPhone asks you to turn on **Developer Mode**
   (Settings → Privacy & Security) and to trust your certificate
   (Settings → General → VPN & Device Management). Do both, then press
   Run again.

With a free Apple ID the app stops opening after 7 days. Connect the
phone and press Run again to renew it; nothing is lost.

Want to look around first? In Xcode choose **Product → Scheme → Edit
Scheme → Run → Arguments**, add `-demo`, and run in the Simulator. The
app then shows sample data and needs neither a router nor an Apple ID.

## 3. Set up the router

1. Stand near the Pi and open the app. Allow Bluetooth when asked.
2. Tap **Porter** in the list. A new router pairs with the first phone
   that connects.
3. Choose a **Wi-Fi name**, a **password** and your **country** (it
   decides which Wi-Fi channels are legal), then tap **Start**.
4. Join that Wi-Fi network from your devices. The QR button on
   **Overview** shows a code they can scan instead of typing.

Out of the box the built-in radio broadcasts your Wi-Fi and the Ethernet
port is how the router gets online. If you have a cable, plug it in and you are online.
If not, read on.

## Getting online

Everything here is on the **Internet** tab. At the top are the ways out,
in the order the router tries them.

| You have | Do this |
|---|---|
| A wired port | Plug in Ethernet. Nothing else to do. |
| Wi-Fi only | Tap **Join a Wi-Fi network** and pick the network. With the Pi alone, the built-in radio does both jobs, and your devices drop off for a moment whenever it joins a different network. With a USB Wi-Fi adapter plugged in, the adapter joins and the built-in radio keeps broadcasting your Wi-Fi, which is faster and steadier. |
| Your phone's data | Plug the phone into one of the Pi's USB ports and turn on Personal Hotspot (iPhone) or USB tethering (Android). An iPhone asks once whether to trust the router: tap **Trust**. Or join the phone's hotspot as a Wi-Fi network. |

Networks you have joined are remembered and rejoined automatically. If
the venue's network uses the same address range as one of yours, the
router moves yours out of the way by itself.

**Order.** The router gets online through the first internet source in
the list that works, and moves to the next when one stops reaching the
internet (a sign-in
page does not count as not working: it waits for you). Tap **Edit** and
drag to change the order, for instance to put your phone last so that
its data is only used when nothing else works.

**Wi-Fi source** has the rest: which radio joins when there are two, the
hardware address the router shows to the network it joins, and **Stop
using Wi-Fi**.

Addresses come from the network by default. Where a network wants a
fixed address instead, set it by hand: for a wired port by tapping
**Ethernet** in the list, for a Wi-Fi network by tapping it under
**Saved Wi-Fi networks** and then **Addresses**. IPv4 and IPv6 are set
separately, each with address, gateway and DNS servers.

### On your provider's line at home

Plugged into a fibre or DSL modem, the wired port may need what your
provider's welcome letter lists. Tap **Ethernet** in the list of
internet sources:

- **PPPoE.** Under IPv4 choose **PPPoE** and enter the PPPoE user name
  and password. The source shows **Signing in to your provider** until
  it is online, and signs in again by itself whenever the provider ends
  the connection.
- **VLAN ID.** If the letter gives one (7, 10 and 35 are common), enter
  it. Leave it empty otherwise.
- **IPv6** needs nothing. Where the provider gives the router IPv6
  addresses for your devices (a "prefix"), each of your networks gets a
  share of them and the page shows the prefix. Your devices then have
  IPv6 addresses of their own on the internet; the router still lets
  nothing in to them that they did not ask for.

Where a network is on both bands the router joins it on 5 GHz, unless
that signal is poor; the band shows next to the network. With one radio
doing both jobs, your Wi-Fi uses the same channel as the network it
joins, and 5 GHz is only used on channels where an access point is allowed
(venues often use the radar channels, which are not). A second adapter
has no such limit.

### When one device's heavy use slows everyone down

Someone uploads their photos, or a console downloads a game, and for
everyone else calls stutter and pages hang. **Smooth out heavy use**
stops that: the router holds the internet source a little below its
real speed and shares it fairly between your devices, so that nothing
has to wait behind the big transfer. It costs a few per cent of the top
speed.

It is set for each internet source, because it needs to know that
source's speeds:

1. Open the source's page. For a wired port tap **Ethernet** in the list
   of internet sources, for a phone on USB tap the phone there, and for
   Wi-Fi tap the network under **Saved Wi-Fi networks**: a hotel's
   connection and the one at home are not equally fast, so each network
   you have joined keeps its own.
2. Tap **Smooth out heavy use** and turn it on.
3. Tap **Measure**. The router tests that source for about 20 seconds
   and fills in a little less than what it found. You can also type the
   speeds. Then tap **Save**.

The speeds have to be what the source really delivers. Set too high,
this does nothing; set too low, the connection is slower than it could
be. Measure again when the speed changes for good, with a new plan for
instance. Once it is on, the page counts how often the router has made a
transfer slow down. If that stays at zero while something big is
downloading or uploading, the speeds are set too high.

Two things it cannot do. A phone's connection changes speed as the
signal does, so one pair of speeds fits it only roughly. And what your
devices send through a VPN reaches the router's queue as one stream:
the big transfer still cannot clog the line, but devices that share the
VPN are not kept from slowing each other.

### Sending some things through a particular source

With more than one internet source connected (fibre and a phone, a
hotel's Wi-Fi and its wired port) the router uses the first that works
for everything. A **Route** can name one of them instead: wherever a
Route is chosen (a device, a group, a network, a rule on the **VPN**
tab, **Everything else**) the internet sources are listed after
**Direct**. The work laptop always through the phone; video through the
wired port.

Under a Route that names a source is one switch, **Only this source**:

- **Off:** while that source is not connected or does not reach the
  internet, the traffic uses whichever source is in use, like everything
  else.
- **On:** the traffic leaves by that source or not at all. While the
  source is not connected, the device is offline. This is for what must
  never use another connection.

The line under the switch says which of the two is the case right now.
DNS lookups follow the traffic here as well: a device routed through a
source asks through that source.

### A source with only so much data

A phone's plan, or a line with a monthly allowance: open the source's
page (as for **Smooth out heavy use**), tap **Data limit**, turn it on,
and enter the amount and whether it is for each month or each day. A
monthly limit can start on the day your plan does.

The router counts what the source carries, and the list of internet
sources shows how much is used. When the amount is reached:

- the router stops using the source until the next day or month begins,
  and goes online through the next one in the list;
- a Route that names the source does what it does when the source is
  not connected: with **Only this source** off the traffic uses the
  source in use, with it on the devices are offline, and their Route
  says why;
- the activity log says so, and the source's page offers **Use anyway
  until then**, which lifts the limit until it starts over.

While the source in use has a data limit, the router also puts off what
it would download for itself: newer ad block lists and the monthly
country database. (A software update is only ever started by you.)

The count is the router's own, from the moment the limit is switched
on. Your provider counts for itself and may count differently, so leave
some room. What the phone uses for itself is not counted.

### Sign-in pages (captive portals)

When the venue wants you to accept terms or enter a room number,
**Overview** shows **Sign-in required**. One of your devices does the
signing in, for everyone:

- On the device named there, connected to *your* Wi-Fi, tap **Open
  sign-in page** (or just open any website). Complete the page.
- If nothing appears, tap **Reconnect device**: that device rejoins your
  Wi-Fi and its own sign-in sheet pops up.
- To use a different device, pick it from the menu on the same card.

Once the venue lets the router through, every device is online and the
section disappears. Until then only the sign-in device can reach the
venue's network; devices you have put behind a VPN kill switch stay
protected.

## Your networks

**Settings → Wi-Fi & networks** is where your own side is set up: the
Wi-Fi names, the networks behind them, which radio broadcasts, and what
each wired port is for. These depend on each other, so nothing there
changes the router until you tap **Apply**. Before you do, the page says
what the changes will do (devices having to reconnect, for instance), or
why they cannot be applied; **Discard** puts everything back.

- **A guest network.** Tap **Add Wi-Fi network**, give it a name and a
  password, and leave it on **A new network**, **Keep apart from your other
  networks**. Guests get
  online, on addresses of their own, and cannot reach your devices.
- **A network** is a set of addresses with its own rules. A Wi-Fi name or
  a wired port belongs to one; a network can have a **Route** (everything
  on it through a VPN, say), and rules on the VPN tab can apply to a
  whole network.
- **Radios.** Each radio either broadcasts your Wi-Fi or does not. The
  Pi's built-in radio broadcasts one Wi-Fi name at a time; a second name
  needs a USB Wi-Fi adapter that can broadcast several, or a second
  radio. The page tells you when a name is not broadcast.
- **Wired ports** can each be an **Internet source**, be for your
  devices, or not be used. Tap a port to choose. A port for your devices
  puts what is plugged into it on the network you pick.
- **Several networks on one cable.** A managed switch, or an access
  point with several Wi-Fi names, takes more than one network over a
  single cable by telling them apart with VLAN tags. Give each network
  that is to travel that way a **VLAN ID** on its page (any number from 1
  to 4094 that your other networks do not use). Then tap the port the
  cable is in and tick those networks under **Tagged networks**. The
  network chosen under **Network** stays on the cable untagged, for
  devices that know nothing of VLANs; choose **None** there if the cable
  is for tagged networks only. The page then says what the port at the
  other end has to be set to: the same VLAN IDs, tagged, and the same
  untagged network. A device that arrives tagged is on its network in
  every way: its addresses, its route, its rules, kept apart or not.
- **Finding devices on another network.** Once the printer, the speakers
  and the TV have a network of their own, phones on your main network no
  longer see them in AirPlay, casting or printing: devices look for each
  other only on the network they are on. Turn on **Let your other
  networks find devices here** on the page of the network those devices
  are on. They then show up on your other networks, except on those you
  keep apart (guests do not get to see your TV). If the network with the
  devices is itself kept apart, phones can still connect to what they
  find, which is all that printing and most casting need. A speaker or
  TV that has to connect back to the phone cannot; if something shows up
  but does not play, that network needs **Keep apart from your other
  networks** turned off.

## Using a VPN

On the **VPN** tab tap **Add VPN** and paste the WireGuard configuration
from your VPN provider or your own server (or import the `.conf` file).

- **Everything through the VPN:** set **Everything else**, the last row
  of the rules, to that VPN.
- **One device:** open it on the **Devices** tab and set its **Route**.
- **A group of devices:** set the **Route** on the group's page.
- **One network:** set its **Route** under Settings → Wi-Fi & networks.
- **Some destinations:** tap **Add rule** and choose sources (devices,
  groups or whole networks) and destinations (domains, address ranges,
  countries, ports), then where that traffic goes: a VPN, **Direct**,
  one internet source (see *Sending some things through a particular
  source*), or **Blocked**.

Rules are tried from the top and traffic follows the first one it fits;
after the rules comes the device's own route, then its group's, then
its network's, then **Everything else**. Tap **Edit**
to reorder, swipe a rule right to turn it off.

**Kill switch** (per VPN, on by default): while the VPN is disconnected,
devices that use it are offline rather than online without it.

**MPQUIC.** Instead of WireGuard, a profile can be a tunnel to your own
[mpquic](https://github.com/ryanzhou/mpquic) server, which spreads
traffic over several paths at once. Choose **MPQUIC** when adding a VPN
and enter the server, any relays (one path each) and the password of
your `mpquic remote`, which has to run with `-u`. Everything above works
the same for it; the profile shows how many of its paths are up.

DNS lookups follow the traffic: a device routed through a VPN uses that
VPN's DNS server. If the profile names none, the DNS servers you set
under Settings are asked through the tunnel, or public ones (1.1.1.1,
9.9.9.9) if you set none; the network you are connected to is not asked
(unless the tunnel only carries a few networks rather than everything).
While a VPN is disconnected, lookups go where the traffic goes: nowhere with
the kill switch on, directly without it.

## Coming in from outside

Nothing on the internet can reach the router or your devices unless you
say so. **Settings → From outside** is where you say so, in three ways.
(The **VPN** tab is the other direction: there the router connects *out*
to a VPN.)

### Reaching home while you are away

Turn on **Enabled** under **Reach home**, then **Add a device** for each
phone or computer of yours that should get in. Give it a name and choose
what it sends through home:

- **Everything:** while connected, all the device does online goes
  through the router and follows the same routes and rules as at home,
  ad blocking included. This is the one for hotel and café Wi-Fi.
- **Only your networks:** the device reaches what is at home (a NAS, a
  printer, a camera) and uses its own connection for everything else.

The app then shows the device's configuration as a QR code. On the
device, open the [WireGuard app](https://www.wireguard.com/install/),
tap the plus and choose **Create from QR code**; for a computer, use
**Copy** or **Share** and import the file. That screen is the only time
the configuration is shown: the router does not keep the device's key.
If it is lost, remove the device and add it again.

Once connected, the device is on your networks as it is at home: it
reaches your other devices (those on a network you keep apart as well),
finds them by name, and the Porter app controls the router from wherever
you are. Each device in the list shows whether it is connected, from
where, and how much it has moved. Switching a device off cuts it off at
once and keeps its place; removing it is for good.

Rules by device or by network do not apply to devices that come in this
way, since they are on none of your networks; **Everything else** and
rules for everyone do. To treat them differently, make a rule for the
address range shown on a device's page (it starts like 10.89.0).

### Forwarding a port

To let the internet reach one thing at home (a game server, a camera):
**Forward a port**, give it a name, choose TCP, UDP or both, the port or
range of ports people connect to, and the device it goes to. **Port on
the device** is for when the device listens on another port than the one
you give out; a range keeps its numbers. **Only from** closes the port
to everyone but the addresses you list.

- The device keeps a fixed address for as long as a port is forwarded to
  it. If it had none, the address it has now becomes its fixed one.
- The same address and port work from inside your networks too, so one
  bookmark does for home and away. (One exception: a device does not
  reach *itself* this way.)
- With an IPv6 connection from your provider, the port is also opened at
  the device's own IPv6 address, where nothing is translated: there it
  is the port the device listens on.
- With more than one internet source, a connection is answered through
  the source it came in by, whichever is in use. The same goes for
  **Reach home**.
- A forwarded port is open to the whole internet. Forward what you mean
  to publish, keep the software behind it up to date, and prefer
  **Reach home** for anything only you use.

### A name instead of an address

Most home connections get a new address now and then. **Dynamic DNS**
keeps a name of yours pointing at the current one; devices you add
under **Reach home** are then given the name to connect to, and keep
working when the address changes. Choose your provider:

- **DuckDNS:** the name (`example.duckdns.org`) and the token from your
  DuckDNS page.
- **Cloudflare:** the full name of the record (`home.example.com`) and
  an API token that may edit the DNS records of that domain.
- **Another provider:** most others take updates the way DynDNS does.
  Enter the name, the update server your provider's instructions give,
  and your user name and password there.
- **An address to fetch:** for anything else, a web address the router
  fetches with `{ip}` replaced by its IPv4 address and `{ip6}` by its
  IPv6 address.

The page shows when the name was last updated and with which address,
or what the provider answered if it refused. **Include IPv6** adds the
router's IPv6 address to the name.

### "Not reachable from outside"

The top of **From outside** says where the router is reached, or why it
is not. The usual reasons:

- **It is behind another router.** The box from your provider has the
  public address and Porter is one of its devices, as it also is on a
  hotel's or a friend's network. On your own line, either set that box
  to *bridge mode* (it then hands the public address to Porter), or have
  it forward the ports to Porter: UDP 51820 for **Reach home**, plus
  whatever you forward. The page names the address to forward to. On
  somebody else's network there is nothing to be done.
- **The provider shares one address among customers** (carrier-grade
  NAT, usual on mobile connections and some fibre). Nothing arrives over
  IPv4 whatever you set up. Many providers hand out a public address of
  your own when asked. If your connection has IPv6, the router can still
  be reached that way: set up dynamic DNS with **Include IPv6** on, and
  make sure the place you connect from has IPv6 too.
- **The router is not online.**

While any of this is switched on, the router asks a Cloudflare page now
and then which address the internet sees it at; that is how it tells
these cases apart.

## Groups and schedules

A group is a set of devices you look after together: the children's
devices, work, the things that have no business online at night. On the
**Devices** tab tap **New group** and name it, then open it and tap
**Choose devices**. (Or open a device and pick its **Group** there.) A
device is in one group at most. The Devices tab lists the groups first,
each with how many of its devices are online and whether it is paused
right now, and under them the devices that are in no group.

On a group's page:

- **Pause internet access** pauses all of its devices until you switch
  it back. **Pause for a while** does it for half an hour, an hour or
  two, and ends by itself.
- **Schedules** are times when its devices have no internet access. Tap
  **Add a schedule**: it starts out as bedtime, Sunday to Thursday from
  21:00 to 07:00, so if that is what you want, tap **Add** and it is
  done. Otherwise change the days and the times first. A group can have
  several schedules.
- While a schedule is in force the page says until when, with **Allow
  until** that time (tonight is skipped, tomorrow is as usual) and
  **Allow for a while** (half an hour more, an hour or two).
- **Route** and **Skip ad blocking** apply to every device in the group.

What a device says itself comes first. A device with a **Route** of its
own keeps it. A device is paused when it is paused itself or its group
is; its page says which, and until when. Switching **Pause internet
access** off on the page of a device that is paused with its group asks
what you mean: that one device until the schedule ends (the laptop, for
homework), or the whole group.

Paused means the same for a group as for one device: nothing of theirs
gets to the internet or to your other networks, over IPv4 or IPv6,
whatever they had open ends, and a port forwarded to one of them is
closed until it is back. A rule on the VPN tab can apply to a group
(**From groups**): it then holds for whichever devices are in it.

**The time.** Schedules go by the clock where you live, daylight saving
included. The app tells the router your phone's time zone the first
time it connects; if the router moves, change it under Settings → Time
zone, which also shows what the router's clock says. The Pi has no
battery for its clock. It learns the time from the internet as soon as
it is online, and from the app whenever that connects. After a power
cut, until one of the two has happened, schedules go by the time the
router last knew: right after a short cut, and behind by as long as the
power was off after a long one, which lasts only until the router is
online again.

## Everyday things

- **Devices.** See what is connected, rename it, **pause** its internet,
  give it a fixed address, see what it has been looking up.
- **Ad blocking.** Settings → Ad blocking. Blocks ad and tracker domains
  for every device. If a site breaks, add it under **Always allow**, or
  turn on **Skip ad blocking** for one device.
- **Traffic.** Overview → Traffic shows how much each device has used;
  **Connections** shows what each is talking to right now, in which
  country, and whether it went through the VPN.
- **Speed test.** Overview → Speed test measures the router's own
  connection, directly or through a VPN. (It measures the venue's
  internet, not the Wi-Fi between you and the router. Where **Smooth out
  heavy use** is on, it measures the speeds the source is held to.)
- **Another phone.** Briefly press the Pi's power button; the light
  blinks fast for two minutes while a new phone can pair. Or use
  Settings → Paired phones. Remove a phone there too.
- **Turning it off.** Hold the power button for a second and release, or
  use Settings → Power off. Simply pulling the plug is safe as well: the
  system is read-only and cannot be corrupted that way.

### From anywhere on your network

The first time, the app finds the router over Bluetooth, and that is how
a phone pairs with it. From then on the app also reaches the router
through your own network whenever the phone is on your Wi-Fi (or on a
wired port of the router), which is a good deal faster and works from
the other end of the house, or with the router in a cupboard.

There is nothing to set up. The app uses whichever of the two works and
moves between them by itself as you come and go; the first time it tries
your network, iOS asks whether Porter may find devices on your local
network. Settings shows under **Connection** which one is in use.

- Only phones that are already paired are let in this way, and only from
  your own networks: never from the internet side, and not from a
  network you keep apart from the others (a guest network).
- Bluetooth stays the way back in. If the phone is not on your Wi-Fi, or
  you said no to the local network question, the app carries on over
  Bluetooth as before. Pairing a new phone always happens over
  Bluetooth, next to the router.
- To have the router answer over Bluetooth only, switch off
  Settings → **Connect over your network too**.

### The light and the button

| Green light | Meaning |
|---|---|
| Slow blink | Waiting for first-time setup |
| Fast blink | A new phone can pair (2 minutes) |
| Steady | Running normally |

| Power button | Does |
|---|---|
| Short press | Lets a new phone pair |
| Hold 1 second, release | Shuts down |
| Press while off | Starts up |

### A status display

A small e-paper display on the router shows at a glance whether it is
online, and how to join your Wi-Fi. It needs no power to keep its
picture, so it shows the last state even with the router unplugged.

**What to buy.** A Waveshare **Pico-ePaper-3.7** (3.7 inches, 480 × 280,
black and white) and eight female-to-female jumper wires, or the cable
that comes with Waveshare's e-paper driver boards. The display is made
for a Raspberry Pi Pico, but its eight pins connect to the Pi 5 like
this:

| Display | Pi header pin | Pi GPIO |
|---|---|---|
| VCC | 1 (3.3 V) | |
| GND | 6 | |
| DIN | 19 | GPIO 10 (SPI0 MOSI) |
| CLK | 23 | GPIO 11 (SPI0 SCLK) |
| CS | 24 | GPIO 8 (SPI0 CE0) |
| DC | 22 | GPIO 25 |
| RST | 11 | GPIO 17 |
| BUSY | 18 | GPIO 24 |

Turn the router off before connecting it. There is nothing to set up:
the router finds the display by itself within a few minutes of it being
connected, and draws on it from then on.

**What it shows.** At the top, in large letters, how the router is
online: **Online**, **Connecting**, **No internet** or **Sign in needed**,
white on black when something is wrong so that it can be seen across a
room, with the router's name and the time of the picture. Below, the
internet source in use, what to do about a problem (which device to sign
in on, for instance), the VPN, the devices online and the traffic of the
last minute; on the right a code to scan with an iPhone's camera to join
your Wi-Fi, with its name and password. At the bottom, when there is
something to say: a data limit nearly used up, a group paused, a Wi-Fi
network that is not broadcast. While the router is not set up, is
ready to pair a phone or installs an update, the display says so, and
when it is turned off or restarts from the app or the power button, it
says that, with the time.

The display changes only when something on it changes, and then mostly
without flashing; every so often, and when the state changes, it
flashes black and white for a few seconds to clear faint traces of
earlier pictures.

In the app, Settings → **Display** (shown while a display is connected)
has the picture as it is on the display and two settings:

- **Upside down**, for a display mounted with its cable on the other side.
- **Show how to join your Wi-Fi**, on at first. Anyone who can see the
  router can then join your Wi-Fi; switch it off where that is not what
  you want, and the display shows the devices and the traffic larger
  instead.

**Refresh now** there clears faint traces of earlier pictures.

### Games on the display

With a display connected, Settings → **Games & apps** has a few things
for children to do on it. Pick one and it starts on the display, which
shows a code: scan it with any phone or tablet that is on your Wi-Fi,
and that becomes the controller. It needs neither the Porter app nor
internet, so it works in a car or on a plane. **Play on this phone**
opens the same page on your own phone.

- **Who's hiding?** is for small children who cannot read yet. An animal
  hides behind tiles on the display; tap the picture of who it is, or
  the eyes to take more tiles away. A wrong guess takes tiles away too,
  so there is no losing. The names are said aloud by phones that can.
- **Silly monsters** is for the same age: tap a head, a body or legs to
  swap it, or the dice for a whole new monster. There are a thousand,
  and each has a silly name of its own, said aloud as well.
- **Feed the pets** is for learning to count to ten. A pet thinks of a
  number of carrots, bones or fish; tap them into its bowl, counted
  aloud, and ring the bell. With too few it asks for the rest, with too
  many it burps and asks again. The numbers grow with every meal.
- **Dragon quest**: a baby dragon is lost. The way leads through a
  forest, dark caves and over the sea to a castle, past animals who need
  something and riddles to solve. In the caves, and for the riddles, only
  the display has the answer. A light bulb says what to do next, nothing
  can be lost, and the quest is saved on the router for another day.
  Every quest is a different one.
- **Treasure island**: dig for a key and then for the treasure it opens,
  by tapping squares of the map. Footprints lead the way. Everyone
  searches the same island, and each one is new.
- **Build a town**: pick houses, roads, a castle or a dinosaur and tap
  where they go. The picture frame leaves the finished town up on the
  display, for a day at most. A town is kept until the router restarts;
  hold the bin to start a new one.
- **What's missing?** Look at a few things on the display; it flashes,
  and one is gone. It starts with three things and ends with six.
- **Drawing board** puts what a finger draws on the display.

Several children can play together, each on a device of their own. The
display takes a second or so to answer a tap, and flashes for a new
picture. It goes back to the status when you tap **Stop**, or when nobody
has played for ten minutes.

The page can do nothing but play: it has no access to the router's
settings, and it is there only while a game runs.

## Troubleshooting

**The router does not appear in the app.** Give it a full minute after
power-on and stay within a few metres. Check that Bluetooth is on and
that the app is allowed to use it (Settings → Porter). If the light is
not blinking at all, the Pi did not boot: re-flash the card. A router
you have already paired with is also found without Bluetooth, as long
as the phone is on its Wi-Fi.

**"Press the power button".** The router already belongs to another
phone. Press the button briefly, then try again.

**The app stopped opening.** With a free Apple ID that happens after 7
days. Connect the phone to your Mac and press Run in Xcode.

**No Wi-Fi network appears after setup.** Open **Overview** and look at
the Wi-Fi card for an error, and check the country is right.

**A second Wi-Fi name says "Not broadcast".** The radio broadcasting
your Wi-Fi can broadcast one name at a time (the Pi's built-in radio
is like that). The second name appears once there is a radio that can
broadcast it: see **Your networks**.

**The phone on USB stays "Turn on the phone's hotspot".** Check that
Personal Hotspot (or USB tethering) is on, and on an iPhone that you
tapped **Trust** when it asked; unplugging and plugging it in again makes
it ask again. Some cables only charge.

**Ethernet says "Wrong user name or password".** Your provider turned
the PPPoE sign-in down. Tap **Ethernet** and type both again exactly as
the provider gave them; a user name often has an `@` part that belongs
to it.

**Ethernet says "No answer from the provider".** Nothing at the other
end of the cable answered the sign-in. Check that the cable goes to the
modem's port for a router, that the modem itself is online, and whether
your provider wants a VLAN ID.

**Calls still stutter with Smooth out heavy use on.** Open the page
for the internet source in use and look at the counts under **Slowed
down** while something big is uploading. If they do not move, the
speeds are set higher than the source delivers: tap **Measure** again,
at a time when the connection is as slow as it gets.

**Online, but a device has no internet.** Check it is not paused, by
itself or with its group (its page on the Devices tab says), and whether
it is routed through a VPN that is down (kill switch).

**A schedule starts or ends at the wrong hour.** Settings → Time zone
shows the time the router has. If the hour is wrong, the time zone is;
choose the one you live in.

**Devices behind a managed switch get no address.** The port on the
switch that the router's cable is in has to be set the way the port's
page in the app says: each tagged network under its VLAN ID, and the
untagged network (some switches call it the native VLAN or PVID) the
same at both ends. A device that was moved to another network keeps its
old address for a while; unplugging its cable for a moment makes it ask
again.

**The printer or TV does not show up from another network.** **Let your
other networks find devices here** has to be on for the network the
printer or TV is on, and the phone has to be on a network that is not
kept apart. Some devices are found in other ways than the one the
router passes on (Sonos speakers and DLNA players, for instance); those
only show up on their own network.

**Seeing what the router is doing.** Put the SD card in your computer
and create an empty file named `porter-debug` on the `BOOTFS` volume.
Boot the Pi with a display (micro-HDMI) and keyboard attached: you get a
command line as root. Useful commands:

```bash
porterctl status
```

```bash
journalctl -u porterd -b --no-pager | tail -60
```

```bash
bluetoothctl show
```

The first shows what the router thinks is happening, the second its log,
the third whether Bluetooth is up. If Bluetooth is the problem you can
still do first-time setup from there:

```bash
porterctl config | sed -e 's/"country": ""/"country": "AU"/' -e 's/"ssid": ""/"ssid": "MyNetwork"/' -e 's/"passphrase": ""/"passphrase": "choose-a-password"/' > /tmp/c.json
```

```bash
porterctl call config.set "{\"config\": $(cat /tmp/c.json)}"
```

Delete the `porter-debug` file when you are done.

**A device you added cannot connect from outside.** Look at the top of
Settings → From outside first: if it says the router is behind another
router, or that your provider shares one address, see ["Not reachable
from outside"](#not-reachable-from-outside). If the address changed
since the device was added and there is no dynamic DNS name, remove the
device and add it again, or better, set up a name first. A device added
before you changed the port has to be added again as well.

**Starting over.** Settings → Reset erases all
settings and pairings. Re-flashing the card does the same.

## Good to know

- **Updating.** Settings → Software shows the router's version and
  whether a newer [release](https://github.com/ryanzhou/porter/releases)
  exists; **Install** downloads it, restarts into it and keeps your
  settings. The card holds the system twice: the update goes into the
  spare copy, and if the new version does not come up properly the
  router goes back to the one before. The router only looks for updates
  when you open that page. The app and the router's software go
  together: after updating one, update the other from the same version.
  An app that is ahead of the router still connects, and offers the
  router's update. (A card flashed before v0.1.0 has to be flashed once
  more.)
- **What the router contacts by itself:** a time server; one small page
  on `captive.apple.com` to detect sign-in pages (the same check an
  iPhone makes); your chosen ad block lists, daily, when ad blocking is
  on; a country database from db-ip.com, monthly (neither of the two
  while the internet source in use has a data limit); and, only while
  something under Settings → From outside is switched on, a page at
  cloudflare.com that tells it its public address (every ten minutes)
  and your dynamic DNS provider (when the address changes, and once a
  day). A speed test
  contacts its test server only when you run one, and the router asks
  github.com for a newer version only when you open Settings → Software. Nothing reports to
  the authors of this project; there is nowhere for it to report to.
- **Security.** The app's connection to the router is encrypted and
  authenticated independently of Bluetooth pairing and of your Wi-Fi
  password, the same way over Bluetooth and over your network, and a
  phone can only pair while the router is new or its button has just
  been pressed, and only over Bluetooth.
  There are no passwords to log in to the router itself; SSH is off
  unless you enable it in Settings, and then only from your own network
  with your key.
  From the internet nothing is let in but what you set up under
  Settings → From outside: the port your own devices reach home
  through, which answers nobody whose key the router does not know, and
  the ports you forward.
- **Ad blocking** works by refusing to look up ad domains. It cannot
  remove ads served from the same place as the content, and a device
  using its own encrypted DNS bypasses it.
- **Country rules** use a public database that is approximate. Global
  services such as public DNS resolvers appear under a single country.
- **IPv6.** Where the internet source gives the router IPv6 addresses
  for your devices (home lines usually do), devices get addresses from
  them and use IPv6 as they would behind any home router. Nothing can
  connect in to them from outside. If there are fewer of those addresses
  than you have networks, your main network has them first. Everywhere
  else (a hotel's Wi-Fi, a phone) devices get private IPv6 addresses and
  the router translates, so for sites that have both, most devices will
  prefer IPv4; IPv6-only sites work. Translation is also used for what
  leaves through a VPN, or through another internet source than the one
  the addresses came from.
- **USB Wi-Fi adapters** that draw a lot of power may need a 5 A power
  supply, or `usb_max_current_enable=1` in `config.txt` on the card.
- **A phone on USB charges from the Pi** while it shares its data. With
  a USB Wi-Fi adapter plugged in as well, a 5 A power supply is the safe
  choice.
- **Many devices on the built-in radio.** The Pi's Wi-Fi chip supports
  only a handful of simultaneous clients with its default firmware.
  [The developer notes](docs/DEVELOPMENT.md#built-in-radio-client-limit)
  describe the alternative firmware.
- **MPQUIC versions.** The image carries one mpquic release, and the
  two ends of a tunnel have to speak the same protocol version. To use a
  newer mpquic without waiting for a new image, enable SSH and copy the
  `mpquic-linux-arm64` binary to `/data/porter/bin/mpquic` on the router.
  It has to be v0.6.0 or newer: the router uses mpquic's network
  interface mode, which older releases do not have.
- **Not included:** OpenVPN, a VPN server, enterprise (username and
  password) Wi-Fi as an internet source, intrusion detection, load
  balancing across several internet sources.

## For developers

How it is built, how to build the image yourself, the tests, and the
control protocol are in [docs/DEVELOPMENT.md](docs/DEVELOPMENT.md) and
[docs/PROTOCOL.md](docs/PROTOCOL.md).

## Licence

[Apache 2.0](LICENSE). [NOTICE](NOTICE) lists the third-party software
and data Porter uses; the software inside a built SD card image keeps its
own licences.

IP geolocation by [DB-IP](https://db-ip.com).
