    "use client";

    import { useEffect, useState } from "react";
    import { housingApi } from "@/lib/auth/api";

    import { type Residence, type DormUnit,type HousingUserLookup, type Stay, ApiError } from "@platform/api-client";
    import { useAuthRedirect } from "@/hooks/use-auth-redirect";
    import AuthHeader from "@/components/auth/login-header/auth-header";
    import AuthFooter from "@/components/auth/page-footer/auth-footer";
    import styles from "./page.module.css";


    function getApiErrorMessage(
    error: unknown,
    fallback: string,
    ): string
    {
    if (!(error instanceof ApiError)) {
        return fallback;
    }

    const problem = error.problem;

    if (error.validationErrors?.length) {
        const messages = error.validationErrors
        .map((item) => item.message)
        .filter((message): message is string =>
            typeof message === "string" && message.trim().length > 0
        );

        if (messages.length > 0) {
        return messages.join(" ");
        }
    }

    if (problem?.detail) {
        return problem.detail;
    }

    if (problem?.title) {
        return problem.title;
    }

    switch (error.status) {
        case 401:
        return "Your session has expired. Please log in again.";

        case 403:
        return "You don't have permission to perform this action.";

        case 404:
        return "The requested student or resource could not be found.";

        case 409:
        return "This operation conflicts with the current housing information.";

        case 422:
        return "Some information is invalid. Please check your input.";

        case 503:
        return "The housing service is temporarily unavailable. Please try again later.";

        default:
        return fallback;
    }
    }

    export default function HousingManagerPage()
    {
    const { shouldWait } = useAuthRedirect({
        whenUnauthenticated: "/login?returnTo=%2Fhousingmanager",
        requiredWorkerRole: "housing_manager",
        whenUnauthorized: "/",
    });

    const [loading, setLoading] = useState(false);
    const [error, setError] = useState("");
    const [email, setEmail] = useState("");
    const [allResidences, setAllResidences] = useState<Residence[]>([]);
    const [student, setStudent] = useState<HousingUserLookup | null>(null);
    const [filteredResidences, setFilteredResidences] = useState<Residence[]>([]);
    const [selectedResidence, setSelectedResidence] = useState<Residence | null>(null);
    const [dormUnits, setDormUnits] = useState<DormUnit[]>([]);
    const [selectedDormUnit, setSelectedDormUnit] = useState<DormUnit | null>(null);
    const [startDate, setStartDate] = useState("");
    const [endDate, setEndDate] = useState("");
    const [success, setSuccess] = useState("");
    const [creating, setCreating] = useState(false);
    const [floorId, setFloorId] = useState("");
    const [unitType, setUnitType] = useState<DormUnit["unitType"] | "">("");
    const [availableFloors, setAvailableFloors] = useState<{ id: number; code: string }[]>([]);
    const [unitsLoading, setUnitsLoading] = useState(false);
    const [existingStay, setExistingStay] = useState<Stay | null>(null);
    const [cancelling, setCancelling] = useState(false);
    const [cancellationReason, setCancellationReason] = useState("");

    useEffect(() => {

        if (shouldWait) 
            return;
        async function loadAllResidences() {
        try {
            const data = await housingApi.listResidences();
            setAllResidences(data);
        }  
        catch (error) {
            setError(getApiErrorMessage(error, "Failed to load residences."),);
        }
        }
        loadAllResidences();
    }, [shouldWait]);

    const residencesToDisplay = student ? filteredResidences : allResidences;

    if (shouldWait) {
        return <p>Checking access permission...</p>;
    }

    async function findStudent() {
        setError("");
        setSuccess("");
        setStudent(null);
        setFilteredResidences([]);
        setSelectedResidence(null);
        setSelectedDormUnit(null);
        setDormUnits([]);
        setFloorId("");
        setUnitType("");
        setAvailableFloors([]);
        setStartDate("");
        setEndDate("");
        setExistingStay(null);
        setCancellationReason("");

        if (!email.trim()) {
            setError("Please enter a student email.");
            return;
        }

        try {
            setLoading(true);
            
            const user = await housingApi.lookupHousingUser({email: email.trim(),});
            
            if (user.role !== "student") {
                setError("This user is not a student.");
                return;
            }
            
            if (user.status !== "active") {
                setError("This student is not active.");
                return;
            }
            
            if (user.gender !== "male" && user.gender !== "female" && user.gender !== "other") {
                setError("Unknown student gender. Please contact the housing administrator.");
                return;
            }
            
            const stays = await housingApi.listStays({studentId: user.id,});
            
            const plannedStay = stays.find((stay) => stay.status === "planned",);
            
            setExistingStay(plannedStay ?? null);
            setStudent(user);
            await loadResidences(user);
        } 
        catch(error) {
            setError(getApiErrorMessage(error, "Student not found. Please check the email."),);  
            } 
        finally {
            setLoading(false);
        }

    }

    async function loadResidences(student: HousingUserLookup) {
        try {
        setError("");

        const data = await housingApi.listResidences();
        if (student.gender === "other") {
            setFilteredResidences(data);
        }
        else{
        const policy = student.gender === "male" ? "male_only" : "female_only";

        setFilteredResidences(
            data.filter((residence) => residence.genderPolicy === policy),
        );
        } 
        }
    catch (error) {
        setError(getApiErrorMessage(error, "Failed to load residences."),);
        }
    }

    async function loadDormUnits(
        residenceId: number,
        filters?: {
        floorId?: number;
        unitType?: DormUnit["unitType"];
        },
    ) {
        setError("");
        setUnitsLoading(true);

        try {
        const data = await housingApi.listDormUnits({
            residenceId,
            ...filters,
        });
        
        if (!filters) {
            const floors = [
                ...new Map(data.map((unit) => [
                unit.floorId,
                {
                    id: unit.floorId,
                    code: unit.code.split("-")[0],
                },
            ]),).values(),];

            setAvailableFloors(floors);
            }

            const filteredUnits = data.filter((unit) => {
            if (filters?.unitType) {
                return unit.unitType === filters.unitType;
                }
            return unit.unitType === "room" || unit.unitType === "apart";
            });

        

        setDormUnits(filteredUnits);
        }catch (error) {
            setError(getApiErrorMessage(error, "Failed to load dorm units."),);
            setDormUnits([]);
            setSelectedDormUnit(null);
        } 
        finally {
        setUnitsLoading(false);
        }
    }

    async function createStay() {
        setError("");
        setSuccess("");

        if (existingStay !== null) {
            setError("Cancel the student's planned stay before creating a new one.");
            return;
        }

        if (!student) {
        setError("Please find a student first.");
        return;
        }
        

        if (!selectedResidence) {
        setError("Please select a residence first.");
        return;
        }

        if (!selectedDormUnit) {
        setError("Please select a dorm unit first.");
        return;
        }

        if (!startDate || !endDate) {
        setError("Please choose both start and end dates.");
        return;
        }

        if (new Date(endDate) <= new Date(startDate)) {
        setError("End date must be after start date.");
        return;
        }

        try {
        setCreating(true);

        await housingApi.createStay({
            studentId: student.id,
            dormUnitId: selectedDormUnit.id,
            startDate,
            endDate,
        });

        setSuccess("Stay created successfully!");
        setEmail("");
        setStudent(null);
        setFilteredResidences([]);
        setSelectedResidence(null);
        setDormUnits([]);
        setSelectedDormUnit(null);
        setFloorId("");
        setUnitType("");
        setAvailableFloors([]);
        setStartDate("");
        setEndDate("");
        
        } catch(error) {
            setError(getApiErrorMessage( error,
        "Failed to create stay. Please try again.",),);
        } 
        finally {
        setCreating(false);
        }
    }

    async function cancelExistingStay() {
            if (!existingStay) 
                return;

            setError("");
            setSuccess("");

            try {
                setCancelling(true);

                const reason = cancellationReason.trim();
                await housingApi.cancelStay(existingStay.id,
                    reason ? { reason } : undefined,
                );
                setExistingStay(null);
                setCancellationReason("");
                setSuccess("Planned stay cancelled successfully. You can now create a new stay.");
            } 
            catch (error) {
                setError(getApiErrorMessage(error,"Failed to cancel the planned stay. Please try again.",),);
            } finally {
                setCancelling(false);
            }
        }

    return (
        <section className={styles.layout}>
        <div className={styles.navbar}>
            <AuthHeader variant="solid" />
        </div>
        <main className={styles.page}>
        <div className={styles.container}>
            <header className={styles.header}>
            <h1 className={styles.title}>Housing Management</h1>
            <p className={styles.description}>
                Find a student, select a residence and dorm unit, then create
                their stay.
            </p>
            </header>

            {success && (
            <div className={`${styles.message} ${styles.success}`} role="status">
                {success}
            </div>
            
            )}
        
            <section className={styles.card}>
            <h2 className={styles.sectionTitle}>1. Find a student</h2>

            <label className={styles.fieldLabel} htmlFor="student-email">
                Student email
            </label>

            <input
                className={styles.input}
                id="student-email"
                type="email"
                placeholder="Enter the student's email"
                value={email}
                onChange={(event) => setEmail(event.target.value)}
            />

            <div className={styles.actionRow}>
                <button
                    className={styles.button}
                    type="button"
                    onClick={findStudent}
                    disabled={loading || cancelling}
                >
                    {loading ? "Searching..." : "Find student"}
                </button>

                {error && (
                    <div className={`${styles.message} ${styles.error}`} role="alert">
                    {error}
                    </div>
                )}
            </div>

            {student && (
                <p className={styles.description}>
                Selected student: <strong>{student.email}</strong>
                </p>
            )}

            {existingStay && (
                <div className={`${styles.message} ${styles.error}`}>
                    <p>This student already has a planned stay.</p>

                    <p>
                    Start date: <strong>{existingStay.startDate}</strong>
                    </p>

                    <p>
                    End date: <strong>{existingStay.endDate}</strong>
                    </p>

                    <label htmlFor="cancellation-reason">
                        Cancellation reason (optional)
                    </label>

                    <input
                    id="cancellation-reason"
                    className={styles.cancellationInput}
                    type="text"
                    value={cancellationReason}
                    onChange={(event) => setCancellationReason(event.target.value)}
                    placeholder="Enter a cancellation reason (optional)"
                    disabled={cancelling}
                    />

                    <button
                    type="button"
                    className={styles.button}
                    onClick={cancelExistingStay}
                    disabled={cancelling}
                    >
                    {cancelling ? "Cancelling..." : "Cancel planned stay"}
                    </button>
                </div>)}

            </section>


            <section className={styles.card}>
            <h2 className={styles.sectionTitle}>2. Select a residence</h2>

            <p className={styles.description}>
                {student
                ? "Choose a residence available for this student's gender."
                : "Find a student first to unlock residence selection."}
            </p>

            <div className={styles.options}>
                {residencesToDisplay.map((residence) => (
                <button
                    key={residence.id}
                    type="button"
                    className={`${styles.button} ${
                    !student ? styles.locked : ""
                    }`}
                    onClick={() => {

                    if (existingStay !== null) 
                        return;

                    if (!student) {
                        setError("Please find a student before selecting a residence.");
                        return;
                    }

                    setError("");
                    setSelectedResidence(residence);
                    setSelectedDormUnit(null);
                    setDormUnits([]);
                    setFloorId("");
                    setUnitType("");
                    setAvailableFloors([]);
                    setStartDate("");
                    setEndDate("");

                    loadDormUnits(residence.id);
                    }}
                    disabled={!student || unitsLoading || existingStay !== null || cancelling}
                >
                    {residence.name}
                </button>
                ))}
            </div>

            {selectedResidence && (
                <p className={styles.description}>
                Selected residence: <strong>{selectedResidence.name}</strong>
                </p>
            )}
            </section>

            <section className={styles.card}>
            <h2 className={styles.sectionTitle}>3. Filter dorm units</h2>

            <p className={styles.description}>
                Choose a unit type or floor to narrow down the available units.
            </p>

            <div className={styles.options}>
                <div style={{ flex: "1 1 220px" }}>
                <label className={styles.fieldLabel} htmlFor="unit-type">
                    Unit type
                </label>

                <select
                    id="unit-type"
                    className={`${styles.select} ${
                    !selectedResidence  || existingStay !== null ? styles.locked : ""
                    }`}
                    value={unitType}
                    disabled={!selectedResidence || existingStay !== null || unitsLoading || cancelling}
                    // onClick={() => {
                    //   if (!cancelling) {
                    //     setError("Please select a residence first.");
                    //   }
                    // }}
                    onChange={(event) => {
                    if (!selectedResidence) return;

                    const value = event.target.value as
                        | DormUnit["unitType"]
                        | "";

                    setError("");
                    setUnitType(value);
                    setSelectedDormUnit(null);

                    loadDormUnits(selectedResidence.id, {
                        unitType: value || undefined,
                        floorId: floorId ? Number(floorId) : undefined,
                    });
                    }}
                >
                    <option value="">All unit types</option>
                    <option value="room">Room</option>
                    <option value="apart">Apartment</option>
                </select>
                </div>

                <div style={{ flex: "1 1 220px" }}>
                <label className={styles.fieldLabel} htmlFor="floor">
                    Floor
                </label>

                <select
                    id="floor"
                    className={`${styles.select} ${
                    !selectedResidence  || existingStay !== null ? styles.locked : ""
                    }`}
                    value={floorId}
                    disabled={!selectedResidence || existingStay !== null || unitsLoading || cancelling}
                    // onClick={() => {
                    //   if (!cancelling) {
                    //     setError("Please select a residence first.");
                    //   }
                    // }}
                    onChange={(event) => {
                    if (!selectedResidence) return;

                    const value = event.target.value;

                    setError("");
                    setFloorId(value);
                    setSelectedDormUnit(null);

                    loadDormUnits(selectedResidence.id, {
                        floorId: value ? Number(value) : undefined,
                        unitType: unitType || undefined,
                    });
                    }}
                >
                    <option value="">All floors</option>

                    {availableFloors.map((floor) => (
                    <option key={floor.id} value={floor.id}>
                        Floor {floor.code}
                    </option>
                    ))}
                </select>
                </div>
            </div>
            </section>

            
            <section className={styles.card}>
            <h2 className={styles.sectionTitle}>4. Select a dorm unit</h2>

            {!selectedResidence ? (
                    <button
                    type="button"
                    className={`${styles.button} ${styles.locked}`}
                    disabled={cancelling}
                    >
                    Select a residence first
                    </button>
            ) : (
                <>
                {unitsLoading && (
                    <p className={styles.description}>
                    Loading dorm units...
                    </p>
                )}
                

                <div className={styles.options}>
                    {dormUnits.map((unit) => (
                    <button
                        key={unit.id}
                        type="button"
                        disabled={existingStay !== null || unitsLoading}
                        className={styles.button}
                        style={{
                        opacity:
                            selectedDormUnit?.id === unit.id ? 1 : 0.85,
                        outline:
                            selectedDormUnit?.id === unit.id
                            ? "2px solid var(--color-focus-ring)"
                            : "none",
                        }}
                        onClick={() => {
                        if (existingStay !== null || unitsLoading) 
                            return;
                        setError("");
                        setSelectedDormUnit(unit);
                        }}
                    >
                        {unit.code} — {unit.unitType}
                    </button>
                    ))}
                </div>

                {!unitsLoading && dormUnits.length === 0 && (
                    <p className={styles.description}>
                    No dorm units found for these filters.
                    </p>
                )}

                {selectedDormUnit && (
                    <p className={styles.description}>
                    Selected unit: <strong>{selectedDormUnit.code}</strong>
                    </p>
                )}
                </>
            )}
            </section>
            
            <section className={styles.card}>
            <h2 className={styles.sectionTitle}>5. Stay details</h2>

            <p className={styles.description}>
                Choose the dates for the student's stay.
            </p>

            <div className={styles.options}>
                <div style={{ flex: "1 1 220px" }}>
                <label className={styles.fieldLabel} htmlFor="start-date">
                    Start date
                </label>

                <input
                    className={`${styles.input} ${
                    !selectedDormUnit   || existingStay ? styles.locked : ""
                    }`}
                    id="start-date"
                    type="date"
                    value={startDate}
                    disabled={!selectedDormUnit || existingStay !== null}
                    readOnly={!selectedDormUnit}
                    onClick={() => {
                    if (!selectedDormUnit) {
                        setError("Please select a dorm unit first.");
                    }
                    }}
                    onChange={(event) => setStartDate(event.target.value)}
                />
                </div>

                <div style={{ flex: "1 1 220px" }}>
                <label className={styles.fieldLabel} htmlFor="end-date">
                    End date
                </label>

                <input
                    className={`${styles.input} ${
                    !selectedDormUnit  || existingStay !== null ?  styles.locked : ""
                    }`}
                    id="end-date"
                    type="date"
                    min={startDate}
                    value={endDate}
                    disabled={!selectedDormUnit || existingStay !== null}
                    readOnly={!selectedDormUnit}
                    onClick={() => {
                    if (!selectedDormUnit) {
                        setError("Please select a dorm unit first.");
                    }
                    }}
                    onChange={(event) => setEndDate(event.target.value)}
                />
                </div>
            </div>
            </section>


            <div className={styles.createStayRow}>
                <button
                type="button"
                className={`${styles.button} ${
                !student ||
                !selectedResidence ||
                !selectedDormUnit ||
                !startDate ||
                !endDate
                    ? styles.locked
                    : ""
                }`}
                disabled={
                creating ||
                !student ||
                !selectedResidence ||
                !selectedDormUnit ||
                !startDate ||
                !endDate ||
                existingStay !== null
                }   
                onClick={createStay}
                >
                    {creating ? "Creating stay..." : "Create stay"}
                </button>
            </div>

        </div>
        </main>
        <AuthFooter />
        </section>
    );
    }
