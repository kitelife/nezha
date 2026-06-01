import {useState, useEffect} from "react";
import {Row, Col, Typography} from "antd";
import {ClockCircleOutlined} from "@ant-design/icons";

const {Text} = Typography;

interface City {
  id: string;
  name: string;
  code: string;
  timezone: string;
}

const CITIES: City[] = [
  {id: "beijing", name: "北京", code: "BJ", timezone: "Asia/Shanghai"},
  {id: "tokyo", name: "东京", code: "TKY", timezone: "Asia/Tokyo"},
  {id: "sydney", name: "悉尼", code: "SYD", timezone: "Australia/Sydney"},
  {id: "mumbai", name: "孟买", code: "BOM", timezone: "Asia/Kolkata"},
  {id: "moscow", name: "莫斯科", code: "MOW", timezone: "Europe/Moscow"},
  {id: "cairo", name: "开罗", code: "CAI", timezone: "Africa/Cairo"},
  {id: "london", name: "伦敦", code: "LON", timezone: "Europe/London"},
  {id: "paris", name: "巴黎", code: "PAR", timezone: "Europe/Paris"},
  {id: "newyork", name: "纽约", code: "NYC", timezone: "America/New_York"},
  {id: "sanfrancisco", name: "旧金山", code: "SFO", timezone: "America/Los_Angeles"},
];

function getTimeInZone(timezone: string): {hours: number; minutes: number; seconds: number; timeStr: string; tzAbbr: string} {
  const now = new Date();
  const parts = new Intl.DateTimeFormat("en-US", {
    timeZone: timezone,
    hour: "numeric",
    minute: "numeric",
    second: "numeric",
    hour12: false,
    timeZoneName: "short",
  }).formatToParts(now);

  let hours = 0, minutes = 0, seconds = 0;
  let tzAbbr = timezone;
  for (const p of parts) {
    if (p.type === "hour") hours = parseInt(p.value, 10);
    if (p.type === "minute") minutes = parseInt(p.value, 10);
    if (p.type === "second") seconds = parseInt(p.value, 10);
    if (p.type === "timeZoneName") tzAbbr = p.value;
  }
  if (hours === 24) hours = 0;

  const timeStr = `${String(hours).padStart(2, "0")}:${String(minutes).padStart(2, "0")}:${String(seconds).padStart(2, "0")}`;
  return {hours, minutes, seconds, timeStr, tzAbbr};
}

function getUtcTimeStr(): string {
  const now = new Date();
  return now.toISOString().replace("T", " ").substring(0, 19) + " UTC";
}

interface AnalogClockProps {
  timezone: string;
  cityName: string;
  code: string;
}

function AnalogClock({timezone, cityName, code}: AnalogClockProps) {
  const [time, setTime] = useState(() => getTimeInZone(timezone));

  useEffect(() => {
    const timer = setInterval(() => {
      setTime(getTimeInZone(timezone));
    }, 1000);
    return () => clearInterval(timer);
  }, [timezone]);

  const cx = 80, cy = 80, r = 70;

  const hourAngle = (time.hours % 12) * 30 + time.minutes * 0.5;
  const minuteAngle = time.minutes * 6 + time.seconds * 0.1;
  const secondAngle = time.seconds * 6;

  const ticks = [];
  for (let i = 0; i < 60; i++) {
    const angle = (i * 6 - 90) * (Math.PI / 180);
    const isHour = i % 5 === 0;
    const innerR = isHour ? r - 12 : r - 6;
    const x1 = cx + innerR * Math.cos(angle);
    const y1 = cy + innerR * Math.sin(angle);
    const x2 = cx + r * Math.cos(angle);
    const y2 = cy + r * Math.sin(angle);
    ticks.push(
      <line
        key={i}
        x1={x1} y1={y1} x2={x2} y2={y2}
        stroke={isHour ? "#333" : "#bbb"}
        strokeWidth={isHour ? 2 : 1}
        strokeLinecap="round"
      />
    );
  }

  return (
    <div style={{textAlign: "center", padding: "8px"}}>
      <svg
        width={160} height={160} viewBox="0 0 160 160"
        style={{
          border: "2px solid #e8e8e8",
          borderRadius: "50%",
          backgroundColor: "#fff",
        }}
      >
        <circle cx={cx} cy={cy} r={r} fill="none" />
        {ticks}

        {/* Hour hand */}
        <line
          x1={cx} y1={cy}
          x2={cx} y2={cy - 40}
          stroke="#333"
          strokeWidth={3}
          strokeLinecap="round"
          transform={`rotate(${hourAngle}, ${cx}, ${cy})`}
        />

        {/* Minute hand */}
        <line
          x1={cx} y1={cy}
          x2={cx} y2={cy - 52}
          stroke="#555"
          strokeWidth={2}
          strokeLinecap="round"
          transform={`rotate(${minuteAngle}, ${cx}, ${cy})`}
        />

        {/* Second hand */}
        <line
          x1={cx} y1={cy}
          x2={cx} y2={cy - 56}
          stroke="#ff4d4f"
          strokeWidth={1}
          strokeLinecap="round"
          transform={`rotate(${secondAngle}, ${cx}, ${cy})`}
        />

        <circle cx={cx} cy={cy} r={3} fill="#333" />
      </svg>

      <div style={{marginTop: 8}}>
        <Text strong style={{fontSize: 14}}>{cityName}</Text>
        <Text type="secondary" style={{marginLeft: 4, fontSize: 12}}>{code}</Text>
      </div>
      <div>
        <Text style={{fontSize: 13, fontFamily: "monospace"}}>{time.timeStr}</Text>
      </div>
      <div>
        <Text type="secondary" style={{fontSize: 11}}>{time.tzAbbr}</Text>
      </div>
    </div>
  );
}

export default function WorldClock() {
  const [utcTime, setUtcTime] = useState(getUtcTimeStr());

  useEffect(() => {
    const timer = setInterval(() => {
      setUtcTime(getUtcTimeStr());
    }, 1000);
    return () => clearInterval(timer);
  }, []);

  return (
    <div>
      {/* UTC time display */}
      <div style={{textAlign: "center", marginBottom: 20}}>
        <ClockCircleOutlined style={{fontSize: 20, marginRight: 8, color: "#1677ff"}} />
        <Text strong style={{fontSize: 20, fontFamily: "'Google Sans Flex', sans-serif"}}>{utcTime}</Text>
      </div>

      {/* Clock grid */}
      <Row gutter={[16, 16]} justify="center">
        {CITIES.map((city) => (
          <Col key={city.id} xs={24} sm={12} md={8} lg={4} xl={4} style={{display: "flex", justifyContent: "center"}}>
            <AnalogClock
              timezone={city.timezone}
              cityName={city.name}
              code={city.code}
            />
          </Col>
        ))}
      </Row>
    </div>
  );
}
