// Package modbus reads BLUETTI power stations over their local Modbus TCP
// server, without the BLUETTI cloud. It only reads: it sends no request that
// changes the station.
//
// The supported models and their fields come from the register maps of
// bluetti-community/bluetti-registers (release 0.0.83, embedded), with the
// per-model behavior that owners found on real hardware ported from
// bluetti-community/bluetti-modbus. [Models] lists them with their product
// names. Field names are those of the register maps, for example
// "ac_o_p_total" for the total AC output power.
//
// # Enabling Modbus TCP
//
// The server is off by default and arrives with an IoT firmware update. On
// most models it is turned on in the station's own web page (http://<station>,
// user admin, the password is the station's Bluetooth password from the
// BLUETTI app, blank if none was set): Settings → Modbus TCP, Enable on, port
// 502, Crypt Enable off. The encrypted mode is not supported. On an EP2000,
// port 502 opens when VPP is enabled in the BLUETTI app.
//
// The server has no authentication: anything on the local network can read
// and write the station once it is enabled.
//
// # Polling
//
// Keep one [Conn] per station and poll it, at about 15 seconds as the
// community integration does; some stations accept only one client at a
// time. A full [Conn.Read] can take up to about 70 requests on models that
// must be read field by field, so a frequent poll should name the fields it
// needs. The package never retries and never reconnects by itself: after a
// failed request the Conn is closed, and the caller dials again. Do not
// reconnect in a tight loop, which has exhausted a station's sockets.
package modbus
