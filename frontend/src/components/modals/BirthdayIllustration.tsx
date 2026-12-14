import { useState } from 'react';

function Cake() {
    return (
        <g>
            <ellipse cx="220" cy="141" rx="86" ry="9" fill="#7474ce" />
            {[194, 220, 246].map(x => (
                <g key={x} transform={`translate(${x} 0)`}>
                    <rect x="-4" y="46" width="8" height="31" rx="3" fill="#7263d6" />
                    <path d="M-4 55l8-5m-8 16 8-5" stroke="#cbc5ff" strokeWidth="4" />
                    <path d="M0 43Q-13 39 1 22Q14 40 0 43" fill="#ff9546" />
                    <path d="M0 43Q-6 39 0 33Q6 39 0 43" fill="#ffeb80" />
                </g>
            ))}
            <rect x="157" y="75" width="126" height="64" rx="10" fill="#ffae72" />
            <path d="M157 111h126v13H157z" fill="#fff3da" />
            <path d="M157 101V81Q157 68 170 68H270Q283 68 283 81V96Q274 113 265 96T247 96V105Q237 122 227 105V96Q219 83 210 96T192 96Q184 83 176 101T157 101" fill="#f35d83" />
            <path d="M172 82l6-3m18-2 5 5m18-3 6-2m21 4 4-5m15 6 5 3" stroke="#fff4cc" strokeWidth="4" strokeLinecap="round" />
        </g>
    );
}

function Gift() {
    return (
        <g>
            <ellipse cx="220" cy="145" rx="78" ry="6" fill="#c2dedc" />
            <path d="M220 61C145 61 176 -15 220 61C264 -15 295 61 220 61Z" fill="none" stroke="#ec5271" strokeWidth="12" />
            <rect x="164" y="69" width="112" height="76" rx="8" fill="#16adab" />
            <path d="M164 77h112v12H164z" fill="#098a94" />
            <rect x="155" y="57" width="130" height="24" rx="6" fill="#44cebf" />
            <path d="M208 57h24v88h-24z" fill="#ff607c" />
            <path d="M208 81h24v8h-24z" fill="#dc4068" />
            <path d="M220 58Q184 66 179 100l11-6 6 9Q197 77 220 58M220 58Q251 61 264 95l-12-5-5 10Q242 76 220 58" fill="#ffbd43" />
            <rect x="208" y="47" width="24" height="18" rx="7" fill="#ff8192" />
        </g>
    );
}

function Balloons() {
    return (
        <g>
            <path d="M174 109Q196 116 220 141L220 91M266 109Q244 116 220 141q-9 7 0 15" fill="none" stroke="#686399" strokeWidth="2" />
            {['#ff6684', '#28bcb1', '#8270eb'].map((color, i) => (
                <g key={color} fill={color} transform={['translate(163 77) rotate(-21)', 'translate(277 77) rotate(21)', 'translate(220 52)'][i]}>
                    <path d="M0 37C-24 34 -49 -29 -5 -36C44 -43 34 24 0 37L6 44H-6Z" />
                    <path d="M-17 -9Q-16 -20 -6 -23" fill="none" stroke="white" opacity=".65" strokeWidth="6" strokeLinecap="round" />
                </g>
            ))}
            <path d="M220 140c-27-23-27 21 0 0 27-23 27 21 0 0" fill="#ff9940" />
        </g>
    );
}

const scenes = [<Cake />, <Gift />, <Balloons />];

export default function BirthdayIllustration() {
    const [index] = useState(() => Math.floor(Math.random() * scenes.length));
    return (
        <svg aria-hidden="true" viewBox="0 0 440 170" width="100%" style={{ display: 'block', marginBottom: 16 }}>
            <rect width="440" height="170" rx="16" fill={['#fff0e9', '#e5faf6', '#efedff'][index]} />
            <g fill="#ffb629">
                <path d="M92 49q0 17 15 17-15 0-15 17 0-17-15-17 15 0 15-17M342 91q0 15 14 15-14 0-14 15 0-15-14-15 14 0 14-15" />
                <circle cx="128" cy="29" r="4" /><circle cx="389" cy="67" r="5" />
            </g>
            <g fill="none" strokeWidth="5" strokeLinecap="round">
                <path stroke="#f66184" d="M46 96q17-13 16 1t16 1M315 30l-5 11M377 128l9 6" />
                <path stroke="#8c7ae5" d="M47 36l8 9M113 126l-6 10M350 49q-8 15 5 12t5 13" />
                <path stroke="#21b8a7" d="M120 85l5 8M312 127l-5 8M390 25l-6 6" />
            </g>
            {scenes[index]}
        </svg>
    );
}
