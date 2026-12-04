import * as THREE from './vendor/three.module.min.js';
import { OrbitControls } from './vendor/OrbitControls.js';
import { ColladaLoader } from './vendor/ColladaLoader.js';

const COLOR_MAP = {
  not_connected: '#D84B44',
  connected_moving: '#00BFFF',
  connected_idle: '#6FA8DC',
};

const BLUEPRINT_INK = {
  offlineBase: '#334155',
  offlineArm: '#4b5e76',
  idleBase: '#4b6b8f',
  idleArm: '#7cc4ff',
  movingArm: '#00d4ff',
};

const DEG2RAD = Math.PI / 180;
const SCENE_SCALE = 100; // 1 meter = 100 units -> 1 unit = 10mm (1cm)

// Exact Dobot Magician URDF dimensions (meters) from magician.xml
const L2_LEN = 0.135;
const L3_LEN = 0.147;
const L4_LEN = 0.060;
const J2_OFF = 20 * DEG2RAD;
const J3_OFF = 7 * DEG2RAD;

const state = {
  payload: null,
  selectedIndex: 0,
  helpOpen: false,
  tool: 'suction',
  view: 'iso',
  targetAngles: [0, 20, 7, 0, 0],
  currentAngles: [0, 20, 7, 0, 0],
  targetPose: null,
  connected: false,
  jointStates: [
    { isMoving: false, isConnected: false, color: COLOR_MAP.not_connected },
    { isMoving: false, isConnected: false, color: COLOR_MAP.not_connected },
    { isMoving: false, isConnected: false, color: COLOR_MAP.not_connected },
    { isMoving: false, isConnected: false, color: COLOR_MAP.not_connected },
    { isMoving: false, isConnected: false, color: COLOR_MAP.not_connected },
  ],
};

// Safe Dobot Magician joint ranges (degrees). J1-J4 are the driven axes;
// the 5th joint (gripper / wrist roll) is shown live but not driven here.
const JOINT_LIMITS = [
  { min: -90, max: 90, step: 1 },    // J1 Base
  { min: -20, max: 85, step: 1 },    // J2 Shoulder
  { min: -20, max: 85, step: 1 },    // J3 Elbow
  { min: -135, max: 135, step: 1 },  // J4 Wrist / roll
];

// ---------------------------------------------------------------------------
// Blueprint Three.js Scene
// ---------------------------------------------------------------------------
const container = document.getElementById('canvas-container');
const scene = new THREE.Scene();
scene.background = new THREE.Color(0x0b0d12);

const camera = new THREE.PerspectiveCamera(
  38,
  container.clientWidth / Math.max(container.clientHeight, 1),
  0.5,
  400,
);

const VIEWS = {
  iso: { pos: new THREE.Vector3(36, 30, 38), target: new THREE.Vector3(9, 13, 0) },
  top: { pos: new THREE.Vector3(10, 62, 0.01), target: new THREE.Vector3(10, 0, 0) },
  front: { pos: new THREE.Vector3(58, 15, 0), target: new THREE.Vector3(8, 13, 0) },
  side: { pos: new THREE.Vector3(10, 15, 58), target: new THREE.Vector3(10, 13, 0) },
};

camera.position.copy(VIEWS.iso.pos);

const renderer = new THREE.WebGLRenderer({ antialias: true });
renderer.setPixelRatio(Math.min(window.devicePixelRatio || 1, 2));
renderer.setSize(container.clientWidth, container.clientHeight);
container.appendChild(renderer.domElement);

const controls = new OrbitControls(camera, renderer.domElement);
controls.enableDamping = true;
controls.dampingFactor = 0.08;
controls.maxPolarAngle = Math.PI * 0.495;
controls.minDistance = 16;
controls.maxDistance = 130;
controls.target.copy(VIEWS.iso.target);
controls.update();

// Engineering blueprint grid (1 unit = 10mm; major lines = 50mm)
const minorGrid = new THREE.GridHelper(80, 80, 0x162030, 0x101722);
scene.add(minorGrid);

const majorGrid = new THREE.GridHelper(80, 16, 0x22324a, 0x1a2638);
majorGrid.position.y = 0.01;
scene.add(majorGrid);

// Reach envelope blueprint arcs (R = 135mm inner, R = 320mm outer)
function makeCircleArc(radiusCm, color, opacity = 0.45, dashed = false) {
  const points = [];
  const segs = 96;
  for (let i = 0; i <= segs; i++) {
    const theta = -Math.PI * 0.75 + (i / segs) * (Math.PI * 1.5);
    points.push(new THREE.Vector3(Math.cos(theta) * radiusCm, 0.02, -Math.sin(theta) * radiusCm));
  }
  const geom = new THREE.BufferGeometry().setFromPoints(points);
  const mat = dashed
    ? new THREE.LineDashedMaterial({ color, transparent: true, opacity, dashSize: 0.9, gapSize: 0.6 })
    : new THREE.LineBasicMaterial({ color, transparent: true, opacity });
  const line = new THREE.Line(geom, mat);
  if (dashed) line.computeLineDistances();
  return line;
}

scene.add(makeCircleArc(32.0, 0x3b689c, 0.42, true));
scene.add(makeCircleArc(13.5, 0x3b689c, 0.28, true));

// Subtle CAD origin axes (X forward, Y left, Z up in Dobot space)
const axisLen = 8;
const originGroup = new THREE.Group();
originGroup.position.set(0, 0.03, 0);
const addAxis = (to, color) => {
  const geom = new THREE.BufferGeometry().setFromPoints([new THREE.Vector3(0, 0, 0), to]);
  originGroup.add(new THREE.Line(geom, new THREE.LineBasicMaterial({ color, transparent: true, opacity: 0.75 })));
};
addAxis(new THREE.Vector3(axisLen, 0, 0), 0xd84b44);  // +X forward
addAxis(new THREE.Vector3(0, 0, -axisLen), 0x38b27b); // +Y left
addAxis(new THREE.Vector3(0, axisLen, 0), 0x5da9ff);  // +Z up
scene.add(originGroup);

// ---------------------------------------------------------------------------
// Dobot Magician URDF Kinematic Hierarchy (ROS Z-up -> Three.js Y-up)
// ---------------------------------------------------------------------------
const robotRoot = new THREE.Group();
// Base bottom sits at z = -0.131m -> raise by +0.131m so base rests on grid y=0
robotRoot.position.set(0, 0.131 * SCENE_SCALE, 0);
robotRoot.rotation.x = -Math.PI / 2;
robotRoot.scale.setScalar(SCENE_SCALE);
scene.add(robotRoot);

const linkBase = new THREE.Group();
robotRoot.add(linkBase);

const joint1Group = new THREE.Group(); // J1 yaw around Z
linkBase.add(joint1Group);

const joint2Group = new THREE.Group(); // J2 pitch around Y
joint1Group.add(joint2Group);

const link2Visual = new THREE.Group();
link2Visual.rotation.y = -J2_OFF;
joint2Group.add(link2Visual);

const joint3Group = new THREE.Group(); // J3 pitch around Y at top of L2
joint3Group.position.set(0, 0, L2_LEN);
joint2Group.add(joint3Group);

const link3Visual = new THREE.Group();
link3Visual.position.set(L2_LEN * Math.sin(J3_OFF), 0, -L2_LEN * Math.cos(J3_OFF));
link3Visual.rotation.y = -(J2_OFF + J3_OFF);
joint3Group.add(link3Visual);

const joint4Group = new THREE.Group(); // Parallel linkage level keeper
joint4Group.position.set(L3_LEN, 0, 0);
joint3Group.add(joint4Group);

const link4Visual = new THREE.Group();
link4Visual.position.set(
  -(L2_LEN * Math.sin(J2_OFF) + L3_LEN * Math.cos(J2_OFF + J3_OFF)),
  0,
  L2_LEN - (L2_LEN * Math.cos(J2_OFF) + L3_LEN * Math.sin(J2_OFF + J3_OFF)),
);
joint4Group.add(link4Visual);

const joint5Group = new THREE.Group(); // J4 end-effector rotation around Z
joint5Group.position.set(L4_LEN, 0, 0);
joint4Group.add(joint5Group);

const link5Visual = new THREE.Group();
link5Visual.position.set(
  -(L2_LEN * Math.sin(J2_OFF) + L3_LEN * Math.cos(J2_OFF + J3_OFF) + L4_LEN),
  0,
  L2_LEN - (L2_LEN * Math.cos(J2_OFF) + L3_LEN * Math.sin(J2_OFF + J3_OFF)),
);
joint5Group.add(link5Visual);

const suctionGroup = new THREE.Group();
const gripperGroup = new THREE.Group();
gripperGroup.visible = false;
link5Visual.add(suctionGroup);
link5Visual.add(gripperGroup);

// Shared materials per link for blueprint line highlighting
const occlusionMat = new THREE.MeshBasicMaterial({
  color: 0x090c12,
  polygonOffset: true,
  polygonOffsetFactor: 1,
  polygonOffsetUnits: 1,
});

const linkMaterials = {
  base: new THREE.LineBasicMaterial({ color: BLUEPRINT_INK.offlineBase, transparent: true, opacity: 0.85 }),
  j1: new THREE.LineBasicMaterial({ color: BLUEPRINT_INK.offlineArm, transparent: true, opacity: 0.92 }),
  j2: new THREE.LineBasicMaterial({ color: BLUEPRINT_INK.offlineArm, transparent: true, opacity: 0.92 }),
  j3: new THREE.LineBasicMaterial({ color: BLUEPRINT_INK.offlineArm, transparent: true, opacity: 0.92 }),
  j4: new THREE.LineBasicMaterial({ color: BLUEPRINT_INK.offlineArm, transparent: true, opacity: 0.92 }),
  j5: new THREE.LineBasicMaterial({ color: BLUEPRINT_INK.offlineArm, transparent: true, opacity: 0.92 }),
};

function convertToBlueprint(daeScene, lineMaterial) {
  // Strip ColladaLoader's Z_UP -> Y_UP rotation because robotRoot already handles Z_UP -> Y_UP
  daeScene.rotation.set(0, 0, 0);
  daeScene.updateMatrixWorld(true);

  const blueprintGroup = new THREE.Group();
  daeScene.traverse((child) => {
    if (!child.isMesh || !child.geometry) return;

    const worldGeom = child.geometry.clone();
    worldGeom.applyMatrix4(child.matrixWorld);

    const occlusionMesh = new THREE.Mesh(worldGeom, occlusionMat);
    blueprintGroup.add(occlusionMesh);

    const edgesGeom = new THREE.EdgesGeometry(worldGeom, 20);
    const lineSegments = new THREE.LineSegments(edgesGeom, lineMaterial);
    blueprintGroup.add(lineSegments);
  });

  return blueprintGroup;
}

// Joint pivot reticle markers
function createPivotMarker(radius) {
  const geom = new THREE.RingGeometry(radius * 0.72, radius, 24);
  const mat = new THREE.MeshBasicMaterial({
    color: COLOR_MAP.not_connected,
    side: THREE.DoubleSide,
    transparent: true,
    opacity: 0.9,
  });
  return new THREE.Mesh(geom, mat);
}

const pivotMarkers = [
  createPivotMarker(0.016),
  createPivotMarker(0.014),
  createPivotMarker(0.013),
  createPivotMarker(0.011),
  createPivotMarker(0.009),
];
pivotMarkers[0].position.set(0, 0, 0.001);
joint1Group.add(pivotMarkers[0]);

pivotMarkers[1].rotation.x = Math.PI / 2;
pivotMarkers[1].position.set(0, 0.025, 0);
joint2Group.add(pivotMarkers[1]);

pivotMarkers[2].rotation.x = Math.PI / 2;
pivotMarkers[2].position.set(0, 0.022, 0);
joint3Group.add(pivotMarkers[2]);

pivotMarkers[3].rotation.x = Math.PI / 2;
pivotMarkers[3].position.set(0, 0.018, 0);
joint4Group.add(pivotMarkers[3]);

pivotMarkers[4].position.set(0, 0, -0.05);
joint5Group.add(pivotMarkers[4]);

// TCP crosshair on ground plane when connected
const tcpReticle = new THREE.Mesh(
  new THREE.RingGeometry(1.1, 1.45, 32),
  new THREE.MeshBasicMaterial({ color: 0xffd60a, side: THREE.DoubleSide, transparent: true, opacity: 0.85 }),
);
tcpReticle.rotation.x = -Math.PI / 2;
tcpReticle.visible = false;
scene.add(tcpReticle);

const tcpPlumbGeom = new THREE.BufferGeometry().setFromPoints([
  new THREE.Vector3(0, 0, 0),
  new THREE.Vector3(0, 10, 0),
]);
const tcpPlumb = new THREE.Line(
  tcpPlumbGeom,
  new THREE.LineDashedMaterial({ color: 0xffd60a, transparent: true, opacity: 0.55, dashSize: 0.6, gapSize: 0.4 }),
);
tcpPlumb.visible = false;
scene.add(tcpPlumb);

// Load all 7 official Dobot Magician Collada meshes
async function loadMagicianMeshes() {
  const loader = new ColladaLoader();
  const loadOne = (file) =>
    new Promise((resolve, reject) => {
      loader.load(`./models/magician/${file}`, resolve, undefined, reject);
    });

  const meshStatus = document.getElementById('mesh-status');
  try {
    const [base, l1, l2, l3, l4, suction, gripper] = await Promise.all([
      loadOne('magicianBase.dae'),
      loadOne('magicianLink1.dae'),
      loadOne('magicianLink2.dae'),
      loadOne('magicianLink3.dae'),
      loadOne('magicianLink4.dae'),
      loadOne('magicianSuctionCup.dae'),
      loadOne('magicianGripper.dae'),
    ]);

    linkBase.add(convertToBlueprint(base.scene, linkMaterials.base));
    joint1Group.add(convertToBlueprint(l1.scene, linkMaterials.j1));
    link2Visual.add(convertToBlueprint(l2.scene, linkMaterials.j2));
    link3Visual.add(convertToBlueprint(l3.scene, linkMaterials.j3));
    link4Visual.add(convertToBlueprint(l4.scene, linkMaterials.j4));
    suctionGroup.add(convertToBlueprint(suction.scene, linkMaterials.j5));
    gripperGroup.add(convertToBlueprint(gripper.scene, linkMaterials.j5));

    meshStatus.textContent = 'SCALE 1:1 MM · URDF MAGICIAN.DAE';
  } catch (err) {
    console.error('Failed to load Collada meshes:', err);
    meshStatus.textContent = `CAD LOAD ERROR: ${err.message || err}`;
  }
}

function setCameraView(viewKey) {
  const preset = VIEWS[viewKey] || VIEWS.iso;
  state.view = viewKey;
  camera.position.copy(preset.pos);
  controls.target.copy(preset.target);
  controls.update();

  document.querySelectorAll('[data-view]').forEach((btn) => {
    btn.classList.toggle('active', btn.dataset.view === viewKey);
  });
}

function setTool(toolKey) {
  state.tool = toolKey;
  suctionGroup.visible = toolKey === 'suction';
  gripperGroup.visible = toolKey === 'gripper';
  document.querySelectorAll('[data-tool]').forEach((btn) => {
    btn.classList.toggle('active', btn.dataset.tool === toolKey);
  });
}

function animate() {
  requestAnimationFrame(animate);

  for (let i = 0; i < 5; i++) {
    state.currentAngles[i] += (state.targetAngles[i] - state.currentAngles[i]) * 0.2;
  }

  const [j1, j2, j3Abs, j4] = state.currentAngles;
  joint1Group.rotation.z = j1 * DEG2RAD;
  joint2Group.rotation.y = j2 * DEG2RAD;
  joint3Group.rotation.y = (j3Abs - j2) * DEG2RAD;
  joint4Group.rotation.y = -j3Abs * DEG2RAD;
  joint5Group.rotation.z = j4 * DEG2RAD;

  // Update blueprint line colors & joint pivot swatches
  const anyConnected = state.connected;
  linkMaterials.base.color.set(anyConnected ? BLUEPRINT_INK.idleBase : BLUEPRINT_INK.offlineBase);

  const linkKeys = ['j1', 'j2', 'j3', 'j4', 'j5'];
  for (let i = 0; i < 5; i++) {
    const js = state.jointStates[i];
    pivotMarkers[i].material.color.set(js.color);
    const mat = linkMaterials[linkKeys[i]];
    if (!js.isConnected) {
      mat.color.set(BLUEPRINT_INK.offlineArm);
    } else if (js.isMoving) {
      mat.color.set(BLUEPRINT_INK.movingArm);
    } else {
      mat.color.set(BLUEPRINT_INK.idleArm);
    }
  }

  if (state.connected && state.targetPose) {
    // Dobot (x forward, y left, z up in mm) -> Three.js (x*0.1, (z+131)*0.1, -y*0.1)
    const tx = state.targetPose.x * 0.1;
    const ty = Math.max(0.1, (state.targetPose.z + 131) * 0.1);
    const tz = -state.targetPose.y * 0.1;
    tcpReticle.position.set(tx, 0.04, tz);
    tcpReticle.visible = true;
    tcpPlumb.geometry.setFromPoints([
      new THREE.Vector3(tx, 0.04, tz),
      new THREE.Vector3(tx, ty, tz),
    ]);
    tcpPlumb.computeLineDistances();
    tcpPlumb.visible = true;
  } else {
    tcpReticle.visible = false;
    tcpPlumb.visible = false;
  }

  controls.update();
  renderer.render(scene, camera);
}

window.addEventListener('resize', () => {
  const width = container.clientWidth;
  const height = Math.max(container.clientHeight, 1);
  camera.aspect = width / height;
  camera.updateProjectionMatrix();
  renderer.setSize(width, height);
});

// ---------------------------------------------------------------------------
// i18n + Omarchy Theme + Sidebar Rendering
// ---------------------------------------------------------------------------
function tr(key) {
  const entries = state.payload?.strings?.entries;
  if (entries && typeof entries[key] === 'string' && entries[key].length > 0) {
    return entries[key];
  }
  return key;
}

function trArgs(key, args) {
  let text = tr(key);
  args.forEach((arg, idx) => {
    text = text.replace(`%${idx + 1}`, String(arg));
  });
  return text;
}

function trCount(key, count) {
  const entries = state.payload?.strings?.entries;
  const entry = entries ? entries[key] : null;
  if (entry && typeof entry === 'object') {
    const form = count === 1 ? 'one' : 'other';
    const template = entry[form] || entry.other || key;
    return template.replace('%n', String(count));
  }
  return `${count} devices`;
}

function formatFixed(value, digits = 1) {
  const decimal = state.payload?.strings?.decimal || '.';
  return Number(value || 0).toFixed(digits).replace('.', decimal);
}

function applyPalette(palette) {
  if (!palette) return;
  const root = document.documentElement.style;
  root.setProperty('--accent', palette.accent);
  root.setProperty('--accent-fg', palette.accentForeground);
  root.setProperty('--bg', palette.background);
  root.setProperty('--bg-dark', palette.darkBackground);
  root.setProperty('--bg-light', palette.lighterBackground);
  root.setProperty('--fg', palette.foreground);
  root.setProperty('--muted', palette.muted);
  root.setProperty('--green', palette.green);
  root.setProperty('--yellow', palette.yellow);
  root.setProperty('--red', palette.red);
  root.setProperty('--selection', palette.selection);
  root.setProperty('--radius', `${palette.radius || 0}px`);

  scene.background.set(palette.background);
  occlusionMat.color.set(palette.background);
  tcpReticle.material.color.set(palette.accent);
  tcpPlumb.material.color.set(palette.accent);
}

function renderUI() {
  const payload = state.payload;
  if (!payload) return;

  applyPalette(payload.palette);
  document.documentElement.dir = payload.strings?.rtl ? 'rtl' : 'ltr';

  const statusPill = document.getElementById('status-pill');
  const statusLabel = document.getElementById('status-label');
  statusPill.classList.remove('status-online', 'status-offline', 'status-connecting');
  if (payload.online) {
    statusPill.classList.add('status-online');
    statusLabel.textContent = tr('Online');
  } else if (payload.error) {
    statusPill.classList.add('status-offline');
    statusLabel.textContent = tr('Offline');
  } else {
    statusPill.classList.add('status-connecting');
    statusLabel.textContent = tr('Connecting');
  }

  const metaGrid = document.getElementById('meta-grid');
  const modeBadge = document.getElementById('mode-badge');
  const startBtn = document.getElementById('start-btn');
  const offlineNote = document.getElementById('offline-note');

  document.getElementById('bridge-section-title').textContent = tr('Bridge');

  if (payload.snapshot) {
    metaGrid.style.display = 'grid';
    offlineNote.style.display = 'none';
    document.getElementById('lab-label').textContent = tr('Lab protocol');
    document.getElementById('lab-value').textContent = payload.snapshot.labVersion || '—';
    document.getElementById('bridge-label').textContent = tr('Bridge');
    document.getElementById('bridge-value').textContent = payload.snapshot.version || '—';
    modeBadge.textContent = payload.snapshot.initializationWrites ? 'RW' : 'RO';
    modeBadge.title = payload.snapshot.initializationWrites
      ? tr('Initialization writes enabled')
      : tr('Read-only device mode');
    startBtn.style.display = 'none';
  } else {
    metaGrid.style.display = 'none';
    modeBadge.textContent = 'DOWN';
    offlineNote.style.display = 'block';
    offlineNote.textContent = payload.error ? tr(payload.error) : tr('Connecting');
    startBtn.style.display = 'inline-block';
  }

  const alertsEl = document.getElementById('alerts');
  alertsEl.innerHTML = '';
  for (const dev of payload.blocked || []) {
    const div = document.createElement('div');
    div.className = 'alert-banner';
    div.textContent = trArgs(
      'Cannot open %1. The device is owned by group %2, and this user is not a member.',
      [dev.path, dev.group],
    );
    alertsEl.appendChild(div);
  }

  const devices = payload.devices || [];
  if (devices.length === 0) {
    state.selectedIndex = 0;
  } else if (state.selectedIndex >= devices.length) {
    state.selectedIndex = devices.length - 1;
  }

  document.getElementById('devices-title').textContent =
    devices.length === 0 ? tr('Devices') : trCount('%n devices', devices.length);

  const deviceListEl = document.getElementById('device-list');
  deviceListEl.innerHTML = '';

  if (devices.length === 0) {
    const empty = document.createElement('div');
    empty.className = 'device-row';
    empty.innerHTML = `<span class="device-sub">${tr('No arm is attached')}</span>`;
    deviceListEl.appendChild(empty);
  } else {
    devices.forEach((dev, idx) => {
      const row = document.createElement('div');
      row.className = `device-row${idx === state.selectedIndex ? ' selected' : ''}`;
      row.addEventListener('click', () => {
        state.selectedIndex = idx;
        renderUI();
      });

      const info = document.createElement('div');
      info.className = 'device-info';
      const name = document.createElement('div');
      name.className = 'device-name mono';
      name.textContent = dev.portName;
      const sub = document.createElement('div');
      sub.className = 'device-sub';
      sub.textContent = dev.model || dev.description || 'USB Serial';
      info.appendChild(name);
      info.appendChild(sub);

      const badge = document.createElement('div');
      const isConn = dev.status === 'connected';
      badge.className = `device-state mono${isConn ? ' connected' : ''}`;
      badge.textContent = isConn ? tr('Connected') : tr('Unconnected');

      row.appendChild(info);
      row.appendChild(badge);
      deviceListEl.appendChild(row);
    });
  }

  const selected = devices[state.selectedIndex] || null;
  const modelLabel = selected?.model || 'DOBOT MAGICIAN';
  document.getElementById('active-model-label').textContent = modelLabel.toUpperCase();
  document.getElementById('dwg-title').textContent = `DWG-01 // ${modelLabel.toUpperCase()} CAD SCHEMATIC`;

  const poseSection = document.getElementById('pose-section');
  const poseGrid = document.getElementById('pose-grid');
  document.getElementById('pose-title').textContent = tr('Pose');

  if (selected && selected.status === 'connected' && selected.pose) {
    state.connected = true;
    state.targetPose = selected.pose;
    poseSection.style.display = 'flex';
    poseGrid.innerHTML = ['x', 'y', 'z', 'r']
      .map(
        (axis) => `
          <div class="pose-cell">
            <span class="pose-axis">${axis.toUpperCase()}</span>
            <span class="pose-val">${formatFixed(selected.pose[axis], 1)}</span>
          </div>
        `,
      )
      .join('');
  } else {
    state.connected = Boolean(selected && selected.status === 'connected');
    state.targetPose = null;
    poseSection.style.display = 'none';
  }

  const joints = selected?.joints || [
    { index: 0, name: 'Base', angle: 0, isMoving: false, isConnected: false, color: COLOR_MAP.not_connected },
    { index: 1, name: 'Shoulder', angle: 20, isMoving: false, isConnected: false, color: COLOR_MAP.not_connected },
    { index: 2, name: 'Elbow', angle: 7, isMoving: false, isConnected: false, color: COLOR_MAP.not_connected },
    { index: 3, name: 'Wrist', angle: 0, isMoving: false, isConnected: false, color: COLOR_MAP.not_connected },
    { index: 4, name: 'Gripper', angle: 0, isMoving: false, isConnected: false, color: COLOR_MAP.not_connected },
  ];

  joints.forEach((joint, idx) => {
    state.jointStates[idx] = {
      isMoving: joint.isMoving,
      isConnected: joint.isConnected,
      color: joint.isConnected
        ? joint.isMoving
          ? COLOR_MAP.connected_moving
          : COLOR_MAP.connected_idle
        : COLOR_MAP.not_connected,
    };
    state.targetAngles[idx] = selected?.pose ? joint.angle : [0, 20, 7, 0, 0][idx];
  });

  const canWrite = Boolean(selected?.status === 'connected' && payload.snapshot?.initializationWrites);
  document.getElementById('joints-list').innerHTML = joints
    .map((joint, idx) => {
      const js = state.jointStates[idx];
      const tag = !joint.isConnected ? 'off' : joint.isMoving ? 'mov' : 'idle';
      const angleText = joint.isConnected ? `${formatFixed(joint.angle, 1)}°` : '—';
      const limit = JOINT_LIMITS[idx];
      const control = limit && canWrite
        ? `
          <div class="joint-control">
            <input type="range" class="joint-slider" data-joint="${idx}" min="${limit.min}" max="${limit.max}" step="${limit.step}" value="${state.targetAngles[idx]}">
            <input type="number" class="joint-input" data-joint="${idx}" min="${limit.min}" max="${limit.max}" step="${limit.step}" value="${state.targetAngles[idx]}">
          </div>
        `
        : `<span class="joint-control-off">—</span>`;
      return `
        <div class="joint-row" data-joint="${idx}">
          <span class="joint-swatch" style="background: ${js.color}"></span>
          <span class="joint-name">J${idx + 1} ${joint.name}</span>
          <span class="joint-angle">${angleText}</span>
          <span class="joint-state-tag">${tag}</span>
          ${control}
        </div>
      `;
    })
    .join('');

  const modeText = payload.snapshot
    ? payload.snapshot.initializationWrites
      ? tr('Initialization writes enabled')
      : tr('Read-only device mode')
    : tr('The bridge is not running.');
  document.getElementById('statusbar-left').textContent = payload.online
    ? `dobotlink ${payload.snapshot.version} · ${trCount('%n devices', devices.length)} · ${modeText}`
    : `dobotlink offline · ${modeText}`;

  document.getElementById('refresh-btn').textContent = tr('Refresh');
  document.getElementById('help-title').textContent = tr('Shortcuts');
  renderHelpRows();
}

function renderHelpRows() {
  const rows = [
    ['?', tr('Show or hide this list')],
    ['Space', tr('Start or refresh the bridge')],
    ['J / ↓', tr('Select the next device')],
    ['K / ↑', tr('Select the previous device')],
    ['1-4', 'Switch view (ISO / TOP / FRONT / SIDE)'],
    ['R', tr('Refresh')],
    ['C', 'Reset 3D camera'],
    ['Q', tr('Quit')],
  ];
  document.getElementById('help-rows').innerHTML = rows
    .map(
      ([key, label]) => `
        <div class="help-row">
          <span class="key-cap mono">${key}</span>
          <span>${label}</span>
        </div>
      `,
    )
    .join('');
}

// ---------------------------------------------------------------------------
// Tauri IPC & Controls
// ---------------------------------------------------------------------------
function tauriInvoke(cmd, args) {
  const invoke = window.__TAURI__?.core?.invoke;
  if (!invoke) {
    return Promise.reject(new Error('Tauri IPC is not available'));
  }
  return invoke(cmd, args);
}

async function refreshState() {
  try {
    state.payload = await tauriInvoke('refresh_state');
    renderUI();
  } catch (err) {
    console.error('Failed to refresh state:', err);
  }
}

async function startOrRefresh() {
  if (state.payload && state.payload.online) {
    await refreshState();
    return;
  }
  try {
    state.payload = await tauriInvoke('start_bridge_service');
    renderUI();
  } catch (err) {
    console.error('Failed to start bridge:', err);
    await refreshState();
  }
}

function selectRelative(delta) {
  const count = state.payload?.devices?.length || 0;
  if (count === 0) return;
  state.selectedIndex = (state.selectedIndex + delta + count) % count;
  renderUI();
}

async function moveJoint(index, angleDeg) {
  const devices = state.payload?.devices || [];
  const selected = devices[state.selectedIndex];
  if (!selected || selected.status !== 'connected') return;
  const limit = JOINT_LIMITS[index];
  if (!limit) return;
  const value = Math.min(Math.max(angleDeg, limit.min), limit.max);
  state.targetAngles[index] = value;
  // PTPCmd mode 2 drives all four arm joints at once (x=J1, y=J2, z=J3, r=J4).
  try {
    await tauriInvoke('move_joint', {
      portName: selected.portName,
      mode: 2,
      j1: state.targetAngles[0],
      j2: state.targetAngles[1],
      j3: state.targetAngles[2],
      j4: state.targetAngles[3],
    });
  } catch (err) {
    console.error('Failed to move joint:', err);
  }
}

function toggleHelp(force) {
  state.helpOpen = typeof force === 'boolean' ? force : !state.helpOpen;
  document.getElementById('help-overlay').classList.toggle('hidden', !state.helpOpen);
}

document.getElementById('start-btn').addEventListener('click', startOrRefresh);
document.getElementById('refresh-btn').addEventListener('click', refreshState);
document.getElementById('camera-btn').addEventListener('click', () => setCameraView('iso'));

document.querySelectorAll('[data-view]').forEach((btn) => {
  btn.addEventListener('click', () => setCameraView(btn.dataset.view));
});

document.querySelectorAll('[data-tool]').forEach((btn) => {
  btn.addEventListener('click', () => setTool(btn.dataset.tool));
});

window.addEventListener('keydown', (event) => {
  if (event.metaKey || event.ctrlKey || event.altKey) return;
  if (event.key === '?' || (event.key === '/' && event.shiftKey)) {
    event.preventDefault();
    toggleHelp();
  } else if (event.key === 'Escape' && state.helpOpen) {
    event.preventDefault();
    toggleHelp(false);
  } else if (event.key === ' ') {
    event.preventDefault();
    startOrRefresh();
  } else if (event.key === 'j' || event.key === 'J' || event.key === 'ArrowDown') {
    event.preventDefault();
    selectRelative(1);
  } else if (event.key === 'k' || event.key === 'K' || event.key === 'ArrowUp') {
    event.preventDefault();
    selectRelative(-1);
  } else if (event.key === '1') {
    setCameraView('iso');
  } else if (event.key === '2') {
    setCameraView('top');
  } else if (event.key === '3') {
    setCameraView('front');
  } else if (event.key === '4') {
    setCameraView('side');
  } else if (event.key === 'r' || event.key === 'R') {
    event.preventDefault();
    refreshState();
  } else if (event.key === 'c' || event.key === 'C') {
    event.preventDefault();
    setCameraView('iso');
  } else if (event.key === 'q' || event.key === 'Q') {
    event.preventDefault();
    tauriInvoke('quit_app').catch(() => window.close());
  }
});

function onJointInput(event) {
  const control = event.target.closest('[data-joint]');
  if (!control) return;
  const idx = Number(control.dataset.joint);
  const value = Number(control.value);
  if (!Number.isFinite(value)) return;
  state.targetAngles[idx] = value;
  const parent = control.parentElement;
  if (!parent) return;
  const pair = control.classList.contains('joint-slider')
    ? parent.querySelector('.joint-input')
    : parent.querySelector('.joint-slider');
  if (pair) pair.value = value;
}

function onJointChange(event) {
  const control = event.target.closest('[data-joint]');
  if (!control) return;
  const idx = Number(control.dataset.joint);
  moveJoint(idx, Number(control.value));
}

async function init() {
  animate();
  loadMagicianMeshes();

  try {
    state.payload = await tauriInvoke('get_app_state');
    renderUI();
  } catch (err) {
    console.error('Failed to load initial state:', err);
  }

  const jointsList = document.getElementById('joints-list');
  jointsList.addEventListener('input', onJointInput);
  jointsList.addEventListener('change', onJointChange);

  const listen = window.__TAURI__?.event?.listen;
  if (listen) {
    await listen('bridge-state-updated', (event) => {
      state.payload = event.payload;
      renderUI();
    });
  }
}

document.addEventListener('DOMContentLoaded', init);
