function Pine({ x, height }: { x: number; height: number }) {
    return (
        <g transform={`translate(${x} 64) scale(${height / 40})`}>
            <path fill="#775948" d="M-1 0v-9h2v9z" />
            <path fill="var(--pine)" d="M0-40l-7 16h3l-6 10h5l-7 10h24L5-14h5L4-24h3z" />
            <path fill="white" opacity=".22" d="M0-40l-7 16h3l-6 10h5l-7 10H0z" />
        </g>
    );
}

function Cottage({ x, scale = 1 }: { x: number; scale?: number }) {
    return (
        <g transform={`translate(${x} 64) scale(${scale})`}>
            <path fill="#a26149" d="M20-20v-12h5v12z" />
            <path fill="#f3d9ae" d="M0 0v-17l10-11 10 11V0z" />
            <path fill="#ce9570" d="M20 0v-17h20V0z" />
            <path fill="var(--roof)" d="M-3-16l13-14h21l13 14H19l-9-10-9 10z" />
            <path fill="#78574c" d="M7 0v-10h6V0z" />
            <path fill="#ffef99" stroke="#99654a" d="M24-12h5v6h-5zM32-12h5v6h-5z" />
        </g>
    );
}

export default function HeaderLandscape() {
    return (
        <svg className="header-landscape" aria-hidden="true" viewBox="0 0 760 64" preserveAspectRatio="xMidYMax meet">
            <circle cx="286" cy="24" r="13" fill="#efb74f" />
            <path fill="#91acc2" opacity=".55" d="M72 64l75-36 21 9 44-27 90 54zm300 0 80-43 32 15 43-25 98 53z" />
            <path fill="#7194ac" d="M133 64l52-29 17 7 52-38 83 60zm309 0 74-31 16 6 36-21 73 46z" />
            <path fill="#f0f7fc" d="M230 22l24-18 25 18-17-6-5 5-7-7zm321 6 17-10 18 11-16-5-4 4-4-3z" />
            <path fill="none" stroke="#68859b" strokeWidth="1.6" strokeLinecap="round"
                d="M363 17q5-1 8 4 2-6 8-7m8-5q4 0 6 3 2-4 6-4m-10 17q3-1 6 3 1-4 5-5" />
            <path fill="var(--hill)" d="M0 64Q74 37 170 51T329 49Q407 33 494 53T644 48Q695 41 760 64Z" />
            {[[54, 22], [70, 37], [84, 26], [116, 19], [177, 32], [190, 23], [218, 16],
                [306, 27], [321, 43], [338, 32], [462, 24], [481, 37], [496, 29],
                [559, 20], [598, 36], [614, 46], [633, 29], [704, 23]].map(([x, height]) =>
                <Pine key={x} x={x} height={height} />
            )}
            <Cottage x={129} scale={0.85} />
            <Cottage x={359} scale={1.2} />
            <Cottage x={415} scale={0.8} />
            <Cottage x={650} />
            {[99, 272, 351, 520, 538, 696].map((x, i) => (
                <g key={x} transform={`translate(${x} 64) scale(${i % 2 ? 0.75 : 1})`}>
                    <path fill="var(--foliage)" d="M0-9c-17 0-13-24 0-26 13 2 17 26 0 26" />
                    <path stroke="#795b46" strokeWidth="1.6" fill="none" d="M0 0v-24m0 10-5-6m5 3 5-5" />
                </g>
            ))}
        </svg>
    );
}
